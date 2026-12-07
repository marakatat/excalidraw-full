package files

import (
	"excalidraw-complete/core"
	"excalidraw-complete/stores"
	"io"
	"net/http"
	"sync"

	"github.com/go-chi/render"
)

type memAsset struct {
	data        []byte
	contentType string
}

var (
	fallbackAssetsMu sync.RWMutex
	fallbackAssets   = make(map[string]memAsset)
)

// HandlePutAsset stores binary/encrypted image assets used in live collaboration
// rooms and encrypted share links, persisting to Supabase Storage when configured.
func HandlePutAsset(store stores.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		assetPath := r.URL.Query().Get("path")
		if assetPath == "" {
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": "path query parameter is required"})
			return
		}

		data, err := io.ReadAll(io.LimitReader(r.Body, 10<<20)) // 10 MiB max
		if err != nil {
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": "failed to read asset body"})
			return
		}
		defer r.Body.Close()

		contentType := r.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "application/octet-stream"
		}

		if assetStore, ok := store.(core.AssetStore); ok {
			if err := assetStore.PutAsset(r.Context(), assetPath, data, contentType); err != nil {
				render.Status(r, http.StatusInternalServerError)
				render.JSON(w, r, map[string]string{"error": "failed to store asset"})
				return
			}
		} else {
			fallbackAssetsMu.Lock()
			fallbackAssets[assetPath] = memAsset{data: data, contentType: contentType}
			fallbackAssetsMu.Unlock()
		}

		render.Status(r, http.StatusOK)
		render.JSON(w, r, map[string]string{"status": "ok"})
	}
}

// HandleGetAsset retrieves a stored binary/encrypted image asset.
func HandleGetAsset(store stores.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		assetPath := r.URL.Query().Get("path")
		if assetPath == "" {
			http.Error(w, "path query parameter is required", http.StatusBadRequest)
			return
		}

		var data []byte
		var contentType string
		if assetStore, ok := store.(core.AssetStore); ok {
			var err error
			data, contentType, err = assetStore.GetAsset(r.Context(), assetPath)
			if err != nil {
				http.Error(w, "asset not found", http.StatusNotFound)
				return
			}
		} else {
			fallbackAssetsMu.RLock()
			entry, ok := fallbackAssets[assetPath]
			fallbackAssetsMu.RUnlock()
			if !ok {
				http.Error(w, "asset not found", http.StatusNotFound)
				return
			}
			data = entry.data
			contentType = entry.contentType
		}

		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		_, _ = w.Write(data)
	}
}
