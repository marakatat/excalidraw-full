package firebase

import (
	"encoding/json"
	"excalidraw-complete/core"
	"excalidraw-complete/stores"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
)

type (
	BatchGetRequest struct {
		Documents []string `json:"documents"`
	}
	BatchGetEmptyResponse struct {
		Missing  string `json:"missing"`
		ReadTime string `json:"readTime"`
	}

	FoundInfoResponse struct {
		Name       string      `json:"name"`
		Fields     interface{} `json:"fields"`
		CreateTime string      `json:"createTime"`
		UpdateTime string      `json:"updateTime"`
	}
	BatchGetExistsResponse struct {
		Found    FoundInfoResponse `json:"found"`
		ReadTime string            `json:"readTime"`
	}

	UpdateRequest struct {
		Name   string      `json:"name"`
		Fields interface{} `json:"fields"`
	}
	WriteRequest struct {
		Update UpdateRequest `json:"update"`
	}
	BatchCommitRequest struct {
		Writes []WriteRequest `json:"writes"`
	}

	WriteResult struct {
		UpdateTime string `json:"updateTime"`
	}
	BatchCommitResponse struct {
		WriteResults []WriteResult `json:"writeResults"`
		CommitTime   string        `json:"commitTime"`
	}
)

var (
	savedItemsMu sync.RWMutex
	savedItems   = make(map[string]interface{})
)

func (body *BatchGetRequest) Bind(r *http.Request) error {
	return nil
}

func (body *BatchCommitRequest) Bind(r *http.Request) error {
	return nil
}

func HandleBatchCommit(store stores.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = chi.URLParam(r, "project_id")
		_ = chi.URLParam(r, "database_id")

		data := &BatchCommitRequest{}
		if err := render.DecodeJSON(r.Body, data); err != nil {
			render.Status(r, http.StatusBadRequest)
			return
		}
		if len(data.Writes) == 0 {
			render.Status(r, http.StatusBadRequest)
			return
		}

		docName := data.Writes[0].Update.Name
		fields := data.Writes[0].Update.Fields

		if collabStore, ok := store.(core.CollabStore); ok {
			rawFields, err := json.Marshal(fields)
			if err != nil {
				render.Status(r, http.StatusBadRequest)
				return
			}
			if err := collabStore.SaveCollabScene(r.Context(), docName, rawFields); err != nil {
				render.Status(r, http.StatusInternalServerError)
				return
			}
		} else {
			savedItemsMu.Lock()
			savedItems[docName] = fields
			savedItemsMu.Unlock()
		}

		now := time.Now().Format(time.RFC3339)
		render.Status(r, http.StatusOK)
		render.JSON(w, r, BatchCommitResponse{
			CommitTime: now,
			WriteResults: []WriteResult{
				{UpdateTime: now},
			},
		})
	}
}

func HandleBatchGet(store stores.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = chi.URLParam(r, "project_id")
		_ = chi.URLParam(r, "database_id")

		data := &BatchGetRequest{}
		if err := render.DecodeJSON(r.Body, data); err != nil {
			render.Status(r, http.StatusBadRequest)
			return
		}
		if len(data.Documents) == 0 {
			render.Status(r, http.StatusBadRequest)
			return
		}

		key := data.Documents[0]
		now := time.Now().Format(time.RFC3339)

		var fields interface{}
		var found bool

		if collabStore, ok := store.(core.CollabStore); ok {
			scene, err := collabStore.GetCollabScene(r.Context(), key)
			if err == nil && scene != nil {
				var parsed interface{}
				if json.Unmarshal(scene.Fields, &parsed) == nil {
					fields = parsed
					found = true
				}
			}
		} else {
			savedItemsMu.RLock()
			fields, found = savedItems[key]
			savedItemsMu.RUnlock()
		}

		if !found {
			render.Status(r, http.StatusOK)
			render.JSON(w, r, []BatchGetEmptyResponse{{
				Missing:  key,
				ReadTime: now,
			}})
			return
		}

		render.Status(r, http.StatusOK)
		render.JSON(w, r, []BatchGetExistsResponse{{
			Found: FoundInfoResponse{
				Name:       key,
				Fields:     fields,
				CreateTime: now,
				UpdateTime: now,
			},
			ReadTime: now,
		}})
	}
}
