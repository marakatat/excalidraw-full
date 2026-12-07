package core

import (
	"bytes"
	"context"
	"encoding/json"
	"time"
)

type (
	Document struct {
		Data bytes.Buffer
	}

	DocumentStore interface {
		FindID(ctx context.Context, id string) (*Document, error)
		Create(ctx context.Context, document *Document) (string, error)
	}

	CollabScene struct {
		RoomKey   string
		Fields    json.RawMessage
		UpdatedAt time.Time
	}

	CollabStore interface {
		GetCollabScene(ctx context.Context, roomKey string) (*CollabScene, error)
		SaveCollabScene(ctx context.Context, roomKey string, fields json.RawMessage) error
	}

	AssetStore interface {
		PutAsset(ctx context.Context, assetPath string, data []byte, contentType string) error
		GetAsset(ctx context.Context, assetPath string) ([]byte, string, error)
	}
)
