package telegram_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

func TestUpdatesImageDocumentRouting(t *testing.T) {
	const (
		token  = "TOKEN"
		userID = 12345
		fileID = "raw-document_file-id"
	)
	for _, tc := range []struct {
		name       string
		chatType   string
		chatID     int64
		mimeType   string
		fileName   string
		wantUserID int64
		wantPhoto  string
	}{
		{"private JPEG", "private", userID, "image/jpeg", "receipt.jpg", userID, fileID},
		{"private PNG", "private", userID, "image/png", "receipt.png", userID, fileID},
		{"private PDF with PNG filename", "private", userID, "application/pdf", "receipt.png", 0, ""},
		{"private GIF", "private", userID, "image/gif", "receipt.gif", 0, ""},
		{"group PNG", "group", -20001, "image/png", "receipt.png", 0, ""},
		{"supergroup JPEG", "supergroup", -1000000020001, "image/jpeg", "receipt.jpg", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/botTOKEN/getUpdates" {
					t.Errorf("unexpected Telegram path %q", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"ok":true,"result":[{"update_id":101,"message":{
					"message_id":1,"date":1700000000,"from":{"id":%d,"is_bot":false,"first_name":"Test"},
					"chat":{"id":%d,"type":%q},
					"document":{"file_id":%q,"file_unique_id":"not-the-file-id","file_name":%q,"mime_type":%q}
				}}]}`, userID, tc.chatID, tc.chatType, fileID, tc.fileName, tc.mimeType)
			}))
			defer server.Close()

			client := telegram.New(token, server.URL, server.Client())
			updates, err := client.Updates(context.Background(), 101)
			if err != nil {
				t.Fatalf("Updates: %v", err)
			}
			if len(updates) != 1 {
				t.Fatalf("Updates returned %d updates, want 1 (including ignored updates)", len(updates))
			}
			if got := updates[0]; got.UserID != tc.wantUserID || got.PhotoID != tc.wantPhoto {
				t.Errorf("update UserID=%d PhotoID=%q, want UserID=%d PhotoID=%q", got.UserID, got.PhotoID, tc.wantUserID, tc.wantPhoto)
			}
		})
	}
}

func TestPhotoDownloadPathSizeLimits(t *testing.T) {
	const (
		token         = "TOKEN"
		fileID        = "raw-download_file-id"
		documentPath  = "documents/file_1.png"
		photoPath     = "photos/file_1.jpg"
		photoLimit    = 10 << 20
		documentLimit = 20 << 20
	)
	for _, tc := range []struct {
		name    string
		path    string
		size    int
		wantErr bool
	}{
		{"document above photo limit", documentPath, 12876698, false},
		{"document at 20 MiB", documentPath, documentLimit, false},
		{"document above 20 MiB", documentPath, documentLimit + 1, true},
		{"photo at 10 MiB", photoPath, photoLimit, false},
		{"photo above 10 MiB", photoPath, photoLimit + 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/botTOKEN/getFile":
					w.Header().Set("Content-Type", "application/json")
					// file_size is optional; the download itself must enforce the limit.
					fmt.Fprintf(w, `{"ok":true,"result":{"file_id":%q,"file_unique_id":"download-unique","file_path":%q}}`, fileID, tc.path)
				case "/file/botTOKEN/" + tc.path:
					w.Header().Set("Content-Type", "application/octet-stream")
					// A rejecting client may close the stream before the last byte.
					_, _ = io.CopyN(w, documentTestBody{}, int64(tc.size))
				default:
					t.Errorf("unexpected Telegram path %q", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			client := telegram.New(token, server.URL, server.Client())
			got, err := client.Photo(context.Background(), fileID)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Photo accepted a %d-byte stream, returning %d bytes", tc.size, len(got))
				}
				return
			}
			if err != nil {
				t.Fatalf("Photo: %v", err)
			}
			if len(got) != tc.size {
				t.Fatalf("Photo returned %d bytes, want %d", len(got), tc.size)
			}
			if bytes.Count(got, []byte{'Z'}) != tc.size {
				t.Error("Photo changed the downloaded bytes")
			}
		})
	}
}

// documentTestBody produces synthetic bytes without allocating a large fixture.
type documentTestBody struct{}

func (documentTestBody) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'Z'
	}
	return len(p), nil
}
