package slack

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type handlerRoundTripper struct {
	h http.Handler
}

func (rt handlerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	rt.h.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func TestClientEndpointsAndAuthHeaders(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/upload-target" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer xoxc-test" {
			t.Errorf("unexpected Authorization: %q", got)
		}
		if got := r.Header.Get("Cookie"); !strings.Contains(got, "d=xoxd-cookie") {
			t.Errorf("unexpected Cookie: %q", got)
		}
		switch r.URL.Path {
		case "/auth.test":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true, "team_id": "T1", "team": "Acme", "user_id": "U1", "user": "kevin",
			})
		case "/client.counts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":       true,
				"channels": []map[string]any{{"id": "C1", "has_unreads": true, "mention_count": 2, "latest": "1700.1"}},
				"ims":      []map[string]any{{"id": "D1", "dm_count": 1, "latest": "1700.2"}},
			})
		case "/chat.postMessage":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true, "channel": "C1", "ts": "1700.5",
				"message": map[string]any{"ts": "1700.5", "text": "hello rex", "user": "U1"},
			})
		case "/files.getUploadURLExternal":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true, "upload_url": "https://mock.slack.test/upload-target", "file_id": "F999",
			})
		case "/files.completeUploadExternal":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case "/client.getWebSocketURL":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "primary_websocket_url": "wss://wss-primary.slack.com/link/"})
		case "/expired":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid_auth"})
		default:
			http.NotFound(w, r)
		}
	})

	cl := NewClient("T1", "xoxc-test", "xoxd-cookie")
	cl.SetBaseURL("https://mock.slack.test")
	cl.SetHTTPClient(&http.Client{Transport: handlerRoundTripper{h: h}})
	cl.minGap = 0

	ctx := context.Background()
	authInfo, err := cl.AuthTest(ctx)
	if err != nil || authInfo.TeamID != "T1" || authInfo.UserID != "U1" {
		t.Fatalf("AuthTest: %+v err=%v", authInfo, err)
	}

	counts, err := cl.ClientCounts(ctx)
	if err != nil || len(counts.Channels) != 1 || counts.Channels[0].MentionCount != 2 || len(counts.IMs) != 1 {
		t.Fatalf("ClientCounts: %+v err=%v", counts, err)
	}

	msg, err := cl.PostMessage(ctx, "C1", "hello rex", "", false)
	if err != nil || msg.TS != "1700.5" {
		t.Fatalf("PostMessage: %+v err=%v", msg, err)
	}

	tmp := filepath.Join(t.TempDir(), "note.txt")
	_ = os.WriteFile(tmp, []byte("attachment"), 0o600)
	fid, err := cl.UploadFile(ctx, "C1", "", tmp, "see attached")
	if err != nil || fid != "F999" {
		t.Fatalf("UploadFile: fid=%q err=%v", fid, err)
	}

	wsURL, err := cl.GetWebSocketURL(ctx)
	if err != nil || !strings.Contains(wsURL, "wss://wss-primary.slack.com/link/") || !strings.Contains(wsURL, "token=xoxc-test") {
		t.Fatalf("GetWebSocketURL: %q err=%v", wsURL, err)
	}

	err = cl.postForm(ctx, "expired", nil, nil)
	if !errors.Is(err, ErrAuthExpired) {
		t.Fatalf("expected ErrAuthExpired, got %v", err)
	}
}
