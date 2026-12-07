package supabase

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"excalidraw-complete/core"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/sirupsen/logrus"
)

const defaultAssetsBucket = "drawings-assets"

type supabaseStore struct {
	baseURL        string
	serviceRoleKey string
	anonKey        string
	bucket         string
	client         *http.Client
}

// NewStore creates a Supabase-backed store using PostgREST and Supabase Storage.
func NewStore() *supabaseStore {
	baseURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	serviceRoleKey := os.Getenv("SUPABASE_SERVICE_ROLE_KEY")
	anonKey := os.Getenv("SUPABASE_ANON_KEY")
	bucket := os.Getenv("SUPABASE_ASSETS_BUCKET")
	if bucket == "" {
		bucket = defaultAssetsBucket
	}

	if baseURL == "" {
		logrus.Fatal("SUPABASE_URL environment variable must be set for supabase storage type")
	}
	if serviceRoleKey == "" {
		logrus.Fatal("SUPABASE_SERVICE_ROLE_KEY environment variable must be set for supabase storage type")
	}

	return &supabaseStore{
		baseURL:        baseURL,
		serviceRoleKey: serviceRoleKey,
		anonKey:        anonKey,
		bucket:         bucket,
		client:         &http.Client{Timeout: 30 * time.Second},
	}
}

func (s *supabaseStore) doRequest(ctx context.Context, method, fullURL string, body []byte, headers map[string]string) ([]byte, int, http.Header, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, 0, nil, err
	}

	req.Header.Set("apikey", s.serviceRoleKey)
	req.Header.Set("Authorization", "Bearer "+s.serviceRoleKey)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, resp.Header, err
	}
	return respBody, resp.StatusCode, resp.Header, nil
}

func (s *supabaseStore) restURL(table string, query url.Values) string {
	u := fmt.Sprintf("%s/rest/v1/%s", s.baseURL, table)
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	return u
}

func encodeStorageObjectPath(objPath string) string {
	parts := strings.Split(strings.TrimPrefix(objPath, "/"), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func (s *supabaseStore) uploadStorageObject(ctx context.Context, objPath string, data []byte, contentType string) error {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	u := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.baseURL, url.PathEscape(s.bucket), encodeStorageObjectPath(objPath))
	respBody, status, _, err := s.doRequest(ctx, http.MethodPost, u, data, map[string]string{
		"Content-Type": contentType,
		"x-upsert":     "true",
	})
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("storage upload failed (%d): %s", status, string(respBody))
	}
	return nil
}

func (s *supabaseStore) downloadStorageObject(ctx context.Context, objPath string) ([]byte, string, error) {
	u := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.baseURL, url.PathEscape(s.bucket), encodeStorageObjectPath(objPath))
	respBody, status, hdr, err := s.doRequest(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, "", err
	}
	if status == http.StatusNotFound || status == http.StatusBadRequest {
		return nil, "", fmt.Errorf("object not found: %s", objPath)
	}
	if status < 200 || status >= 300 {
		return nil, "", fmt.Errorf("storage download failed (%d): %s", status, string(respBody))
	}
	return respBody, hdr.Get("Content-Type"), nil
}

func (s *supabaseStore) deleteStorageObjects(ctx context.Context, prefixes []string) {
	if len(prefixes) == 0 {
		return
	}
	u := fmt.Sprintf("%s/storage/v1/object/%s", s.baseURL, url.PathEscape(s.bucket))
	payload, _ := json.Marshal(map[string][]string{"prefixes": prefixes})
	_, status, _, err := s.doRequest(ctx, http.MethodDelete, u, payload, map[string]string{
		"Content-Type": "application/json",
	})
	if err != nil || status >= 300 {
		logrus.WithError(err).WithField("status", status).Warn("Failed to delete storage objects")
	}
}

// =============================================================================
// DocumentStore implementation (anonymous encrypted share links /api/v2/post/)
// =============================================================================

type sharedDocRow struct {
	ID          string    `json:"id"`
	StoragePath string    `json:"storage_path"`
	CreatedAt   time.Time `json:"created_at,omitempty"`
}

func (s *supabaseStore) Create(ctx context.Context, document *core.Document) (string, error) {
	id := ulid.Make().String()
	storagePath := path.Join("shared-documents", id)

	if err := s.uploadStorageObject(ctx, storagePath, document.Data.Bytes(), "application/octet-stream"); err != nil {
		return "", fmt.Errorf("failed to upload shared document: %w", err)
	}

	rowPayload, _ := json.Marshal(sharedDocRow{
		ID:          id,
		StoragePath: storagePath,
	})

	respBody, status, _, err := s.doRequest(ctx, http.MethodPost, s.restURL("shared_documents", nil), rowPayload, map[string]string{
		"Content-Type": "application/json",
		"Prefer":       "return=minimal",
	})
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("failed to insert shared_documents row (%d): %s", status, string(respBody))
	}

	return id, nil
}

func (s *supabaseStore) FindID(ctx context.Context, id string) (*core.Document, error) {
	q := url.Values{}
	q.Set("id", "eq."+id)
	q.Set("select", "id,storage_path")
	q.Set("limit", "1")

	respBody, status, _, err := s.doRequest(ctx, http.MethodGet, s.restURL("shared_documents", q), nil, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("failed to query shared_documents (%d): %s", status, string(respBody))
	}

	var rows []sharedDocRow
	if err := json.Unmarshal(respBody, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("document with id %s not found", id)
	}

	data, _, err := s.downloadStorageObject(ctx, rows[0].StoragePath)
	if err != nil {
		return nil, err
	}

	return &core.Document{Data: *bytes.NewBuffer(data)}, nil
}

// =============================================================================
// CanvasStore & ShareStore implementation (`drawings` + `drawing_assets`)
// =============================================================================

type drawingRow struct {
	ID          string          `json:"id"`
	UserID      string          `json:"user_id"`
	FolderID    *string         `json:"folder_id,omitempty"`
	Title       string          `json:"title"`
	Thumbnail   string          `json:"thumbnail,omitempty"`
	Data        json.RawMessage `json:"data,omitempty"`
	StoragePath *string         `json:"storage_path,omitempty"`
	IsPublic    bool            `json:"is_public"`
	ShareID     *string         `json:"share_id,omitempty"`
	CreatedAt   time.Time       `json:"created_at,omitempty"`
	UpdatedAt   time.Time       `json:"updated_at,omitempty"`
}

type drawingAssetRow struct {
	ID          string `json:"id"`
	DrawingID   string `json:"drawing_id"`
	UserID      string `json:"user_id"`
	StoragePath string `json:"storage_path"`
	MimeType    string `json:"mime_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

func (r *drawingRow) toCoreCanvas(rawData []byte) *core.Canvas {
	return &core.Canvas{
		ID:        r.ID,
		UserID:    r.UserID,
		FolderID:  r.FolderID,
		Name:      r.Title,
		Thumbnail: r.Thumbnail,
		IsPublic:  r.IsPublic,
		ShareID:   r.ShareID,
		Data:      rawData,
		CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt,
	}
}

func decodeDataURL(dataURL string) ([]byte, string, bool) {
	if !strings.HasPrefix(dataURL, "data:") {
		return nil, "", false
	}
	commaIdx := strings.Index(dataURL, ",")
	if commaIdx == -1 {
		return nil, "", false
	}
	meta := dataURL[5:commaIdx]
	payload := dataURL[commaIdx+1:]
	isBase64 := strings.HasSuffix(meta, ";base64")
	mimeType := strings.TrimSuffix(meta, ";base64")
	if idx := strings.Index(mimeType, ";"); idx != -1 && !isBase64 {
		mimeType = mimeType[:idx]
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	if isBase64 {
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return nil, "", false
		}
		return decoded, mimeType, true
	}
	return []byte(dataURL), "text/plain;charset=utf-8", false
}

func encodeDataURL(raw []byte, mimeType string, storedContentType string) string {
	if strings.HasPrefix(storedContentType, "text/plain") && strings.HasPrefix(string(raw), "data:") {
		return string(raw)
	}
	if mimeType == "" {
		mimeType = storedContentType
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

// offloadCanvasAssets uploads embedded binary files in `files` to the
// `drawings-assets` Supabase Storage bucket and strips large base64 dataURLs
// from the JSONB payload stored in Postgres.
func (s *supabaseStore) offloadCanvasAssets(ctx context.Context, userID, drawingID string, rawJSON []byte) (json.RawMessage, []drawingAssetRow, error) {
	var sceneMap map[string]interface{}
	if err := json.Unmarshal(rawJSON, &sceneMap); err != nil {
		return nil, nil, err
	}

	filesRaw, hasFiles := sceneMap["files"].(map[string]interface{})
	if !hasFiles || len(filesRaw) == 0 {
		cleaned, err := json.Marshal(sceneMap)
		return cleaned, nil, err
	}

	assets := make([]drawingAssetRow, 0, len(filesRaw))
	for fileID, entry := range filesRaw {
		fileObj, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		storagePath := path.Join(userID, drawingID, fileID)
		mimeType, _ := fileObj["mimeType"].(string)
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}

		dataURL, _ := fileObj["dataURL"].(string)
		if dataURL != "" {
			bytesToUpload, uploadMIME, _ := decodeDataURL(dataURL)
			if bytesToUpload == nil {
				bytesToUpload = []byte(dataURL)
				uploadMIME = "text/plain;charset=utf-8"
			}
			if err := s.uploadStorageObject(ctx, storagePath, bytesToUpload, uploadMIME); err != nil {
				return nil, nil, fmt.Errorf("failed to upload asset %s: %w", fileID, err)
			}
			fileObj["dataURL"] = ""
			fileObj["storagePath"] = storagePath
			assets = append(assets, drawingAssetRow{
				ID:          fileID,
				DrawingID:   drawingID,
				UserID:      userID,
				StoragePath: storagePath,
				MimeType:    mimeType,
				SizeBytes:   int64(len(bytesToUpload)),
			})
		} else if existingPath, ok := fileObj["storagePath"].(string); ok && existingPath != "" {
			assets = append(assets, drawingAssetRow{
				ID:          fileID,
				DrawingID:   drawingID,
				UserID:      userID,
				StoragePath: existingPath,
				MimeType:    mimeType,
			})
		}
	}

	cleaned, err := json.Marshal(sceneMap)
	return cleaned, assets, err
}

// rehydrateCanvasAssets restores offloaded `files` dataURLs from Supabase Storage.
func (s *supabaseStore) rehydrateCanvasAssets(ctx context.Context, rawJSON json.RawMessage) ([]byte, error) {
	if len(rawJSON) == 0 {
		return []byte("{}"), nil
	}
	var sceneMap map[string]interface{}
	if err := json.Unmarshal(rawJSON, &sceneMap); err != nil {
		return rawJSON, nil
	}

	filesRaw, hasFiles := sceneMap["files"].(map[string]interface{})
	if !hasFiles || len(filesRaw) == 0 {
		return rawJSON, nil
	}

	changed := false
	for _, entry := range filesRaw {
		fileObj, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		dataURL, _ := fileObj["dataURL"].(string)
		storagePath, _ := fileObj["storagePath"].(string)
		if dataURL == "" && storagePath != "" {
			rawBytes, contentType, err := s.downloadStorageObject(ctx, storagePath)
			if err != nil {
				logrus.WithError(err).WithField("storagePath", storagePath).Warn("Failed to rehydrate drawing asset")
				continue
			}
			mimeType, _ := fileObj["mimeType"].(string)
			fileObj["dataURL"] = encodeDataURL(rawBytes, mimeType, contentType)
			delete(fileObj, "storagePath")
			changed = true
		}
	}

	if !changed {
		return rawJSON, nil
	}
	return json.Marshal(sceneMap)
}

func (s *supabaseStore) List(ctx context.Context, userID string) ([]*core.Canvas, error) {
	q := url.Values{}
	q.Set("user_id", "eq."+userID)
	q.Set("select", "id,user_id,folder_id,title,thumbnail,is_public,share_id,created_at,updated_at")
	q.Set("order", "updated_at.desc")

	respBody, status, _, err := s.doRequest(ctx, http.MethodGet, s.restURL("drawings", q), nil, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("failed to list drawings (%d): %s", status, string(respBody))
	}

	var rows []drawingRow
	if err := json.Unmarshal(respBody, &rows); err != nil {
		return nil, err
	}

	canvases := make([]*core.Canvas, 0, len(rows))
	for i := range rows {
		canvases = append(canvases, rows[i].toCoreCanvas(nil))
	}
	return canvases, nil
}

func (s *supabaseStore) Get(ctx context.Context, userID, id string) (*core.Canvas, error) {
	q := url.Values{}
	q.Set("user_id", "eq."+userID)
	q.Set("id", "eq."+id)
	q.Set("select", "id,user_id,folder_id,title,thumbnail,data,is_public,share_id,created_at,updated_at")
	q.Set("limit", "1")

	respBody, status, _, err := s.doRequest(ctx, http.MethodGet, s.restURL("drawings", q), nil, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("failed to get drawing (%d): %s", status, string(respBody))
	}

	var rows []drawingRow
	if err := json.Unmarshal(respBody, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("canvas not found")
	}

	rehydrated, err := s.rehydrateCanvasAssets(ctx, rows[0].Data)
	if err != nil {
		return nil, err
	}
	return rows[0].toCoreCanvas(rehydrated), nil
}

func (s *supabaseStore) Save(ctx context.Context, canvas *core.Canvas) error {
	if canvas.UserID == "" || canvas.ID == "" {
		return fmt.Errorf("user_id and canvas id are required")
	}

	// Verify ownership if the drawing ID already exists
	checkQ := url.Values{}
	checkQ.Set("id", "eq."+canvas.ID)
	checkQ.Set("select", "id,user_id")
	checkQ.Set("limit", "1")
	checkBody, checkStatus, _, err := s.doRequest(ctx, http.MethodGet, s.restURL("drawings", checkQ), nil, nil)
	if err != nil {
		return err
	}
	if checkStatus < 200 || checkStatus >= 300 {
		return fmt.Errorf("failed to verify drawing ownership (%d): %s", checkStatus, string(checkBody))
	}
	var existing []struct {
		ID     string `json:"id"`
		UserID string `json:"user_id"`
	}
	if err := json.Unmarshal(checkBody, &existing); err != nil {
		return err
	}
	if len(existing) > 0 && existing[0].UserID != canvas.UserID {
		return fmt.Errorf("forbidden: drawing belongs to another user")
	}

	cleanedJSON, assets, err := s.offloadCanvasAssets(ctx, canvas.UserID, canvas.ID, canvas.Data)
	if err != nil {
		return err
	}

	if len(existing) > 0 {
		// Update existing row without clobbering folder_id, is_public, or share_id
		patchMap := map[string]interface{}{
			"title":     canvas.Name,
			"thumbnail": canvas.Thumbnail,
			"data":      json.RawMessage(cleanedJSON),
		}
		if canvas.FolderID != nil {
			patchMap["folder_id"] = *canvas.FolderID
		}
		patchBody, _ := json.Marshal(patchMap)
		patchQ := url.Values{}
		patchQ.Set("id", "eq."+canvas.ID)
		patchQ.Set("user_id", "eq."+canvas.UserID)

		respBody, status, _, err := s.doRequest(ctx, http.MethodPatch, s.restURL("drawings", patchQ), patchBody, map[string]string{
			"Content-Type": "application/json",
			"Prefer":       "return=minimal",
		})
		if err != nil {
			return err
		}
		if status < 200 || status >= 300 {
			return fmt.Errorf("failed to update drawing (%d): %s", status, string(respBody))
		}
	} else {
		insertMap := map[string]interface{}{
			"id":        canvas.ID,
			"user_id":   canvas.UserID,
			"title":     canvas.Name,
			"thumbnail": canvas.Thumbnail,
			"data":      json.RawMessage(cleanedJSON),
		}
		if canvas.FolderID != nil && *canvas.FolderID != "" {
			insertMap["folder_id"] = *canvas.FolderID
		}
		insertBody, _ := json.Marshal(insertMap)

		respBody, status, _, err := s.doRequest(ctx, http.MethodPost, s.restURL("drawings", nil), insertBody, map[string]string{
			"Content-Type": "application/json",
			"Prefer":       "return=minimal",
		})
		if err != nil {
			return err
		}
		if status < 200 || status >= 300 {
			return fmt.Errorf("failed to insert drawing (%d): %s", status, string(respBody))
		}
	}

	// Sync drawing_assets metadata rows
	if len(assets) > 0 {
		assetPayload, _ := json.Marshal(assets)
		aq := url.Values{}
		aq.Set("on_conflict", "drawing_id,id")
		respBody, status, _, err := s.doRequest(ctx, http.MethodPost, s.restURL("drawing_assets", aq), assetPayload, map[string]string{
			"Content-Type": "application/json",
			"Prefer":       "resolution=merge-duplicates,return=minimal",
		})
		if err != nil || status >= 300 {
			logrus.WithError(err).WithField("status", status).WithField("body", string(respBody)).Warn("Failed to sync drawing_assets metadata")
		}
	}

	return nil
}

func (s *supabaseStore) Delete(ctx context.Context, userID, id string) error {
	// Fetch asset paths to clean up from storage bucket
	aq := url.Values{}
	aq.Set("drawing_id", "eq."+id)
	aq.Set("user_id", "eq."+userID)
	aq.Set("select", "storage_path")
	if abody, astatus, _, aerr := s.doRequest(ctx, http.MethodGet, s.restURL("drawing_assets", aq), nil, nil); aerr == nil && astatus >= 200 && astatus < 300 {
		var assets []struct {
			StoragePath string `json:"storage_path"`
		}
		if json.Unmarshal(abody, &assets) == nil && len(assets) > 0 {
			paths := make([]string, 0, len(assets))
			for _, a := range assets {
				if a.StoragePath != "" {
					paths = append(paths, a.StoragePath)
				}
			}
			s.deleteStorageObjects(ctx, paths)
		}
	}

	dq := url.Values{}
	dq.Set("id", "eq."+id)
	dq.Set("user_id", "eq."+userID)
	respBody, status, _, err := s.doRequest(ctx, http.MethodDelete, s.restURL("drawings", dq), nil, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("failed to delete drawing (%d): %s", status, string(respBody))
	}
	return nil
}

func (s *supabaseStore) SetCanvasShare(ctx context.Context, userID, canvasID string, isPublic bool) (*core.Canvas, error) {
	existing, err := s.Get(ctx, userID, canvasID)
	if err != nil {
		return nil, err
	}

	shareID := existing.ShareID
	if isPublic && (shareID == nil || *shareID == "") {
		newShareID := ulid.Make().String()
		shareID = &newShareID
	}

	patchMap := map[string]interface{}{
		"is_public": isPublic,
	}
	if shareID != nil {
		patchMap["share_id"] = *shareID
	}
	patchBody, _ := json.Marshal(patchMap)

	q := url.Values{}
	q.Set("id", "eq."+canvasID)
	q.Set("user_id", "eq."+userID)

	respBody, status, _, err := s.doRequest(ctx, http.MethodPatch, s.restURL("drawings", q), patchBody, map[string]string{
		"Content-Type": "application/json",
		"Prefer":       "return=representation",
	})
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("failed to update share settings (%d): %s", status, string(respBody))
	}

	var rows []drawingRow
	if err := json.Unmarshal(respBody, &rows); err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("canvas not found")
	}
	return rows[0].toCoreCanvas(nil), nil
}

func (s *supabaseStore) GetSharedCanvas(ctx context.Context, shareID string) (*core.Canvas, error) {
	q := url.Values{}
	q.Set("share_id", "eq."+shareID)
	q.Set("is_public", "eq.true")
	q.Set("select", "id,user_id,folder_id,title,thumbnail,data,is_public,share_id,created_at,updated_at")
	q.Set("limit", "1")

	respBody, status, _, err := s.doRequest(ctx, http.MethodGet, s.restURL("drawings", q), nil, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("failed to fetch shared drawing (%d): %s", status, string(respBody))
	}

	var rows []drawingRow
	if err := json.Unmarshal(respBody, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("shared canvas not found")
	}

	rehydrated, err := s.rehydrateCanvasAssets(ctx, rows[0].Data)
	if err != nil {
		return nil, err
	}
	return rows[0].toCoreCanvas(rehydrated), nil
}

// =============================================================================
// FolderStore implementation
// =============================================================================

type folderRow struct {
	ID        string    `json:"id,omitempty"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	ParentID  *string   `json:"parent_id,omitempty"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

func (r *folderRow) toCoreFolder() *core.Folder {
	return &core.Folder{
		ID:        r.ID,
		UserID:    r.UserID,
		Name:      r.Name,
		ParentID:  r.ParentID,
		CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt,
	}
}

func (s *supabaseStore) ListFolders(ctx context.Context, userID string) ([]*core.Folder, error) {
	q := url.Values{}
	q.Set("user_id", "eq."+userID)
	q.Set("select", "id,user_id,name,parent_id,created_at,updated_at")
	q.Set("order", "name.asc")

	respBody, status, _, err := s.doRequest(ctx, http.MethodGet, s.restURL("folders", q), nil, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("failed to list folders (%d): %s", status, string(respBody))
	}

	var rows []folderRow
	if err := json.Unmarshal(respBody, &rows); err != nil {
		return nil, err
	}

	folders := make([]*core.Folder, 0, len(rows))
	for i := range rows {
		folders = append(folders, rows[i].toCoreFolder())
	}
	return folders, nil
}

func (s *supabaseStore) CreateFolder(ctx context.Context, folder *core.Folder) (*core.Folder, error) {
	payload := map[string]interface{}{
		"user_id": folder.UserID,
		"name":    folder.Name,
	}
	if folder.ParentID != nil && *folder.ParentID != "" {
		payload["parent_id"] = *folder.ParentID
	}
	body, _ := json.Marshal(payload)

	respBody, status, _, err := s.doRequest(ctx, http.MethodPost, s.restURL("folders", nil), body, map[string]string{
		"Content-Type": "application/json",
		"Prefer":       "return=representation",
	})
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("failed to create folder (%d): %s", status, string(respBody))
	}

	var rows []folderRow
	if err := json.Unmarshal(respBody, &rows); err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("failed to decode created folder")
	}
	return rows[0].toCoreFolder(), nil
}

func (s *supabaseStore) UpdateFolder(ctx context.Context, userID, id, name string) (*core.Folder, error) {
	body, _ := json.Marshal(map[string]string{"name": name})
	q := url.Values{}
	q.Set("id", "eq."+id)
	q.Set("user_id", "eq."+userID)

	respBody, status, _, err := s.doRequest(ctx, http.MethodPatch, s.restURL("folders", q), body, map[string]string{
		"Content-Type": "application/json",
		"Prefer":       "return=representation",
	})
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("failed to update folder (%d): %s", status, string(respBody))
	}

	var rows []folderRow
	if err := json.Unmarshal(respBody, &rows); err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("folder not found")
	}
	return rows[0].toCoreFolder(), nil
}

func (s *supabaseStore) DeleteFolder(ctx context.Context, userID, id string) error {
	q := url.Values{}
	q.Set("id", "eq."+id)
	q.Set("user_id", "eq."+userID)

	respBody, status, _, err := s.doRequest(ctx, http.MethodDelete, s.restURL("folders", q), nil, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("failed to delete folder (%d): %s", status, string(respBody))
	}
	return nil
}

func (s *supabaseStore) MoveCanvasToFolder(ctx context.Context, userID, canvasID string, folderID *string) error {
	if folderID != nil && *folderID != "" {
		// Ensure target folder belongs to user
		fq := url.Values{}
		fq.Set("id", "eq."+*folderID)
		fq.Set("user_id", "eq."+userID)
		fq.Set("select", "id")
		fbody, fstatus, _, ferr := s.doRequest(ctx, http.MethodGet, s.restURL("folders", fq), nil, nil)
		if ferr != nil || fstatus < 200 || fstatus >= 300 {
			return fmt.Errorf("failed to verify target folder")
		}
		var folders []folderRow
		if json.Unmarshal(fbody, &folders) != nil || len(folders) == 0 {
			return fmt.Errorf("target folder not found")
		}
	}

	patchMap := map[string]interface{}{
		"folder_id": folderID,
	}
	body, _ := json.Marshal(patchMap)
	q := url.Values{}
	q.Set("id", "eq."+canvasID)
	q.Set("user_id", "eq."+userID)

	respBody, status, _, err := s.doRequest(ctx, http.MethodPatch, s.restURL("drawings", q), body, map[string]string{
		"Content-Type": "application/json",
		"Prefer":       "return=minimal",
	})
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("failed to move drawing to folder (%d): %s", status, string(respBody))
	}
	return nil
}

// =============================================================================
// CollabStore implementation (`collab_scenes`)
// =============================================================================

type collabSceneRow struct {
	RoomKey   string          `json:"room_key"`
	Fields    json.RawMessage `json:"fields"`
	UpdatedAt time.Time       `json:"updated_at,omitempty"`
}

func (s *supabaseStore) GetCollabScene(ctx context.Context, roomKey string) (*core.CollabScene, error) {
	q := url.Values{}
	q.Set("room_key", "eq."+roomKey)
	q.Set("select", "room_key,fields,updated_at")
	q.Set("limit", "1")

	respBody, status, _, err := s.doRequest(ctx, http.MethodGet, s.restURL("collab_scenes", q), nil, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("failed to get collab scene (%d): %s", status, string(respBody))
	}

	var rows []collabSceneRow
	if err := json.Unmarshal(respBody, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("collab scene not found")
	}
	return &core.CollabScene{
		RoomKey:   rows[0].RoomKey,
		Fields:    rows[0].Fields,
		UpdatedAt: rows[0].UpdatedAt,
	}, nil
}

func (s *supabaseStore) SaveCollabScene(ctx context.Context, roomKey string, fields json.RawMessage) error {
	payload, _ := json.Marshal(collabSceneRow{
		RoomKey: roomKey,
		Fields:  fields,
	})
	q := url.Values{}
	q.Set("on_conflict", "room_key")

	respBody, status, _, err := s.doRequest(ctx, http.MethodPost, s.restURL("collab_scenes", q), payload, map[string]string{
		"Content-Type": "application/json",
		"Prefer":       "resolution=merge-duplicates,return=minimal",
	})
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("failed to save collab scene (%d): %s", status, string(respBody))
	}
	return nil
}

// =============================================================================
// AssetStore implementation (collab / share binary files in `drawings-assets`)
// =============================================================================

func sanitizeAssetPath(assetPath string) (string, error) {
	cleaned := path.Clean("/" + assetPath)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || cleaned == "." || strings.Contains(cleaned, "..") {
		return "", fmt.Errorf("invalid asset path")
	}
	return path.Join("assets", cleaned), nil
}

func (s *supabaseStore) PutAsset(ctx context.Context, assetPath string, data []byte, contentType string) error {
	objPath, err := sanitizeAssetPath(assetPath)
	if err != nil {
		return err
	}
	return s.uploadStorageObject(ctx, objPath, data, contentType)
}

func (s *supabaseStore) GetAsset(ctx context.Context, assetPath string) ([]byte, string, error) {
	objPath, err := sanitizeAssetPath(assetPath)
	if err != nil {
		return nil, "", err
	}
	return s.downloadStorageObject(ctx, objPath)
}
