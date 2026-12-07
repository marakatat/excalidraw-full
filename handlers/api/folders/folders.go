package folders

import (
	"encoding/json"
	"excalidraw-complete/core"
	"excalidraw-complete/middleware"
	"excalidraw-complete/stores"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
)

func HandleListFolders(store stores.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := middleware.GetUserID(r.Context())
		if !ok {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "User claims not found"})
			return
		}

		folderStore, ok := store.(core.FolderStore)
		if !ok {
			render.JSON(w, r, []*core.Folder{})
			return
		}

		folders, err := folderStore.ListFolders(r.Context(), userID)
		if err != nil {
			render.Status(r, http.StatusInternalServerError)
			render.JSON(w, r, map[string]string{"error": "Failed to list folders"})
			return
		}
		if folders == nil {
			folders = []*core.Folder{}
		}
		render.JSON(w, r, folders)
	}
}

func HandleCreateFolder(store stores.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := middleware.GetUserID(r.Context())
		if !ok {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "User claims not found"})
			return
		}

		folderStore, ok := store.(core.FolderStore)
		if !ok {
			render.Status(r, http.StatusNotImplemented)
			render.JSON(w, r, map[string]string{"error": "Folders are not supported by the active storage backend"})
			return
		}

		var req struct {
			Name     string  `json:"name"`
			ParentID *string `json:"parentId,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": "Invalid JSON body"})
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": "Folder name is required"})
			return
		}

		created, err := folderStore.CreateFolder(r.Context(), &core.Folder{
			UserID:   userID,
			Name:     name,
			ParentID: req.ParentID,
		})
		if err != nil {
			render.Status(r, http.StatusInternalServerError)
			render.JSON(w, r, map[string]string{"error": "Failed to create folder"})
			return
		}

		render.Status(r, http.StatusCreated)
		render.JSON(w, r, created)
	}
}

func HandleUpdateFolder(store stores.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := middleware.GetUserID(r.Context())
		if !ok {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "User claims not found"})
			return
		}

		folderStore, ok := store.(core.FolderStore)
		if !ok {
			render.Status(r, http.StatusNotImplemented)
			render.JSON(w, r, map[string]string{"error": "Folders are not supported by the active storage backend"})
			return
		}

		id := chi.URLParam(r, "id")
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": "Invalid JSON body"})
			return
		}
		name := strings.TrimSpace(req.Name)
		if id == "" || name == "" {
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": "Folder id and name are required"})
			return
		}

		updated, err := folderStore.UpdateFolder(r.Context(), userID, id, name)
		if err != nil {
			render.Status(r, http.StatusNotFound)
			render.JSON(w, r, map[string]string{"error": "Folder not found"})
			return
		}

		render.JSON(w, r, updated)
	}
}

func HandleDeleteFolder(store stores.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := middleware.GetUserID(r.Context())
		if !ok {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "User claims not found"})
			return
		}

		folderStore, ok := store.(core.FolderStore)
		if !ok {
			render.Status(r, http.StatusNotImplemented)
			render.JSON(w, r, map[string]string{"error": "Folders are not supported by the active storage backend"})
			return
		}

		id := chi.URLParam(r, "id")
		if id == "" {
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": "Folder id is required"})
			return
		}

		if err := folderStore.DeleteFolder(r.Context(), userID, id); err != nil {
			render.Status(r, http.StatusInternalServerError)
			render.JSON(w, r, map[string]string{"error": "Failed to delete folder"})
			return
		}

		render.JSON(w, r, map[string]string{"status": "deleted"})
	}
}
