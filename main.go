package main

import (
	"embed"
	_ "embed"
	"encoding/json"
	"excalidraw-complete/handlers/api/documents"
	"excalidraw-complete/handlers/api/files"
	"excalidraw-complete/handlers/api/firebase"
	"excalidraw-complete/handlers/api/folders"
	"excalidraw-complete/handlers/api/kv"
	"excalidraw-complete/handlers/api/openai"
	"excalidraw-complete/handlers/auth"
	authMiddleware "excalidraw-complete/middleware"
	"excalidraw-complete/stores"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/render"
	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
	"github.com/zishang520/engine.io/v2/types"
	"github.com/zishang520/engine.io/v2/utils"
	socketio "github.com/zishang520/socket.io/v2/socket"
)

type (
	UserToFollow struct {
		SocketId string `json:"socketId"`
		Username string `json:"username"`
	}

	OnUserFollowedPayload struct {
		UserToFollow UserToFollow `json:"userToFollow"`
		Action       string       `json:"action"` // "FOLLOW" | "UNFOLLOW"
	}

	PublicConfig struct {
		SupabaseURL     string `json:"supabaseUrl"`
		SupabaseAnonKey string `json:"supabaseAnonKey"`
		StorageType     string `json:"storageType"`
	}
)

//go:embed all:frontend
var assets embed.FS

func getPublicConfig() PublicConfig {
	storageType := os.Getenv("STORAGE_TYPE")
	if storageType == "" {
		storageType = "memory"
	}
	return PublicConfig{
		SupabaseURL:     strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"),
		SupabaseAnonKey: os.Getenv("SUPABASE_ANON_KEY"),
		StorageType:     storageType,
	}
}

func handleConfig() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		render.JSON(w, r, getPublicConfig())
	}
}

func handleHealthz() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		render.Status(r, http.StatusOK)
		render.JSON(w, r, map[string]string{"status": "ok"})
	}
}

func handleUI() http.HandlerFunc {
	sub, err := fs.Sub(assets, "frontend")
	if err != nil {
		panic(err)
	}

	return func(w http.ResponseWriter, r *http.Request) {
		reqPath := r.URL.Path
		if reqPath == "/" || reqPath == "" {
			reqPath = "/index.html"
		}

		f, err := sub.Open(strings.TrimPrefix(reqPath, "/"))
		if err != nil {
			if os.IsNotExist(err) && !strings.Contains(reqPath, ".") {
				reqPath = "/index.html"
				f, err = sub.Open("index.html")
			} else {
				http.NotFound(w, r)
				return
			}
		}

		if err != nil {
			http.Error(w, "File not found", http.StatusNotFound)
			return
		}
		defer f.Close()

		fileContent, err := io.ReadAll(f)
		if err != nil {
			http.Error(w, "Error reading file", http.StatusInternalServerError)
			return
		}

		contentType := http.DetectContentType(fileContent)
		switch {
		case strings.HasSuffix(reqPath, ".js") || strings.HasSuffix(reqPath, ".mjs"):
			contentType = "application/javascript"
		case strings.HasSuffix(reqPath, ".html"):
			contentType = "text/html; charset=utf-8"
		case strings.HasSuffix(reqPath, ".css"):
			contentType = "text/css"
		case strings.HasSuffix(reqPath, ".wasm"):
			contentType = "application/wasm"
		case strings.HasSuffix(reqPath, ".tsx"):
			contentType = "text/typescript"
		case strings.HasSuffix(reqPath, ".png"):
			contentType = "image/png"
		case strings.HasSuffix(reqPath, ".svg"):
			contentType = "image/svg+xml"
		case strings.HasSuffix(reqPath, ".json") || strings.HasSuffix(reqPath, ".webmanifest"):
			contentType = "application/json"
		case strings.HasSuffix(reqPath, ".ico"):
			contentType = "image/x-icon"
		case strings.HasSuffix(reqPath, ".woff2"):
			contentType = "font/woff2"
		}

		// Rewrite text/JS/HTML payloads when needed (Firestore mock host + runtime config injection)
		isTextAsset := strings.HasSuffix(reqPath, ".js") || strings.HasSuffix(reqPath, ".mjs") || strings.HasSuffix(reqPath, ".html")
		outputBytes := fileContent
		if isTextAsset {
			backendHost := os.Getenv("EXCALIDRAW_BACKEND_HOST")
			if backendHost == "" {
				backendHost = r.Host
			}
			modifiedContent := strings.ReplaceAll(string(fileContent), "firestore.googleapis.com", backendHost)

			isHTTPS := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
			if !isHTTPS {
				modifiedContent = strings.ReplaceAll(modifiedContent, "ssl=!0", "ssl=0")
				modifiedContent = strings.ReplaceAll(modifiedContent, "ssl:!0", "ssl:0")
			}

			if strings.HasSuffix(reqPath, ".html") {
				cfgJSON, _ := json.Marshal(getPublicConfig())
				configScript := fmt.Sprintf("<script>window.__EXCALIDRAW_CONFIG__=%s;</script></head>", string(cfgJSON))
				modifiedContent = strings.Replace(modifiedContent, "</head>", configScript, 1)
			}
			outputBytes = []byte(modifiedContent)
		}

		w.Header().Set("Content-Type", contentType)
		if _, err = w.Write(outputBytes); err != nil {
			http.Error(w, "Error serving file", http.StatusInternalServerError)
			return
		}
	}
}

func setupRouter(store stores.Store) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.Logger)

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "Content-Length", "X-CSRF-Token", "Token", "session", "Origin", "Host", "Connection", "Accept-Encoding", "Accept-Language", "X-Requested-With"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/healthz", handleHealthz())
	r.Get("/api/config", handleConfig())

	r.Route("/v1/projects/{project_id}/databases/{database_id}", func(r chi.Router) {
		r.Post("/documents:commit", firebase.HandleBatchCommit(store))
		r.Post("/documents:batchGet", firebase.HandleBatchGet(store))
	})

	r.Route("/api/v2", func(r chi.Router) {
		// Protected routes scoped to the authenticated Supabase user
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.AuthJWT)
			r.Route("/kv", func(r chi.Router) {
				r.Get("/", kv.HandleListCanvases(store))
				r.Route("/{key}", func(r chi.Router) {
					r.Get("/", kv.HandleGetCanvas(store))
					r.Put("/", kv.HandleSaveCanvas(store))
					r.Delete("/", kv.HandleDeleteCanvas(store))
					r.Put("/folder", kv.HandleMoveCanvasFolder(store))
					r.Post("/share", kv.HandleSetCanvasShare(store, true))
					r.Delete("/share", kv.HandleSetCanvasShare(store, false))
				})
			})
			r.Route("/folders", func(r chi.Router) {
				r.Get("/", folders.HandleListFolders(store))
				r.Post("/", folders.HandleCreateFolder(store))
				r.Route("/{id}", func(r chi.Router) {
					r.Put("/", folders.HandleUpdateFolder(store))
					r.Delete("/", folders.HandleDeleteFolder(store))
				})
			})
			r.Route("/chat", func(r chi.Router) {
				r.Post("/completions", openai.HandleChatCompletion())
			})
		})

		// Public shared drawing route (only returns rows where is_public = true)
		r.Get("/shared/{shareId}", kv.HandleGetSharedCanvas(store))

		// Binary assets for live collaboration rooms and encrypted share links
		r.Route("/files", func(r chi.Router) {
			r.Get("/", files.HandleGetAsset(store))
			r.Put("/", files.HandlePutAsset(store))
			r.Post("/", files.HandlePutAsset(store))
		})

		// Routes for anonymous encrypted document sharing (#json=id,key)
		r.Post("/post/", documents.HandleCreate(store))
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", documents.HandleGet(store))
		})
	})

	r.Route("/auth", func(r chi.Router) {
		r.Get("/login", auth.HandleLogin)
		r.Get("/callback", auth.HandleCallback)
	})

	return r
}

func setupSocketIO() *socketio.Server {
	opts := socketio.DefaultServerOptions()
	opts.SetMaxHttpBufferSize(5000000)
	opts.SetPath("/socket.io")
	opts.SetAllowEIO3(true)
	opts.SetCors(&types.Cors{
		Origin:      "*",
		Credentials: true,
	})
	ioo := socketio.NewServer(nil, opts)

	ioo.On("connection", func(clients ...any) {
		socket := clients[0].(*socketio.Socket)
		me := socket.Id()
		myRoom := socketio.Room(me)
		ioo.To(myRoom).Emit("init-room")
		utils.Log().Printf("init room %v\n", myRoom)
		socket.On("join-room", func(datas ...any) {
			room := socketio.Room(datas[0].(string))
			utils.Log().Printf("Socket %v has joined %v\n", me, room)
			socket.Join(room)
			ioo.In(room).FetchSockets()(func(usersInRoom []*socketio.RemoteSocket, _ error) {
				if len(usersInRoom) <= 1 {
					ioo.To(myRoom).Emit("first-in-room")
				} else {
					utils.Log().Printf("emit new user %v in room %v\n", me, room)
					socket.Broadcast().To(room).Emit("new-user", me)
				}

				newRoomUsers := []socketio.SocketId{}
				for _, user := range usersInRoom {
					newRoomUsers = append(newRoomUsers, user.Id())
				}
				utils.Log().Printf(" room %v has users %v\n", room, newRoomUsers)
				ioo.In(room).Emit(
					"room-user-change",
					newRoomUsers,
				)
			})
		})
		socket.On("server-broadcast", func(datas ...any) {
			roomID := datas[0].(string)
			utils.Log().Printf(" user %v sends update to room %v\n", me, roomID)
			socket.Broadcast().To(socketio.Room(roomID)).Emit("client-broadcast", datas[1], datas[2])
		})
		socket.On("server-volatile-broadcast", func(datas ...any) {
			roomID := datas[0].(string)
			utils.Log().Printf(" user %v sends volatile update to room %v\n", me, roomID)
			socket.Volatile().Broadcast().To(socketio.Room(roomID)).Emit("client-broadcast", datas[1], datas[2])
		})

		socket.On("user-follow", func(datas ...any) {
			// TODO()
		})
		socket.On("disconnecting", func(datas ...any) {
			for _, currentRoom := range socket.Rooms().Keys() {
				ioo.In(currentRoom).FetchSockets()(func(usersInRoom []*socketio.RemoteSocket, _ error) {
					otherClients := []socketio.SocketId{}
					utils.Log().Printf("disconnecting %v from room %v\n", me, currentRoom)
					for _, userInRoom := range usersInRoom {
						if userInRoom.Id() != me {
							otherClients = append(otherClients, userInRoom.Id())
						}
					}
					if len(otherClients) > 0 {
						utils.Log().Printf("leaving user, room %v has users  %v\n", currentRoom, otherClients)
						ioo.In(currentRoom).Emit(
							"room-user-change",
							otherClients,
						)
					}
				})
			}
		})
		socket.On("disconnect", func(datas ...any) {
			socket.RemoveAllListeners("")
			socket.Disconnect(true)
		})
	})
	return ioo
}

func waitForShutdown(ioo *socketio.Server) {
	exit := make(chan struct{})
	SignalC := make(chan os.Signal, 1)

	signal.Notify(SignalC, os.Interrupt, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	go func() {
		for s := range SignalC {
			switch s {
			case os.Interrupt, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT:
				close(exit)
				return
			}
		}
	}()

	<-exit
	ioo.Close(nil)
	fmt.Println("Shutting down...")
	os.Exit(0)
}

func resolveListenAddress(flagVal string) string {
	if flagVal != "" {
		return flagVal
	}
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		return ":" + strings.TrimPrefix(port, ":")
	}
	return ":3002"
}

func main() {
	if err := godotenv.Load(); err != nil {
		logrus.Info("No .env file found")
	}

	listenAddress := flag.String("listen", "", "The address to listen on (defaults to :$PORT or :3002).")
	logLevel := flag.String("loglevel", "info", "The log level (debug, info, warn, error).")
	flag.Parse()

	level, err := logrus.ParseLevel(*logLevel)
	if err != nil {
		logrus.Fatalf("Invalid log level: %v", err)
	}
	logrus.SetLevel(level)
	logrus.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})

	auth.InitAuth()
	openai.Init()
	store := stores.GetStore()

	r := setupRouter(store)

	ioo := setupSocketIO()
	r.Mount("/socket.io/", ioo.ServeHandler(nil))
	r.NotFound(handleUI())

	addr := resolveListenAddress(*listenAddress)
	logrus.WithField("addr", addr).Info("starting server")
	go func() {
		if err := http.ListenAndServe(addr, r); err != nil {
			logrus.WithField("event", "start server").Fatal(err)
		}
	}()

	logrus.Debug("Server is running in the background")
	waitForShutdown(ioo)
}
