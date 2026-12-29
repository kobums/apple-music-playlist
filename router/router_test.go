package router

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// post sends body to /api/playlists. With no user token the handler answers 401
// before it talks to Apple, so 401 here means "the body reached the handler".
func post(t *testing.T, body []byte, encodings ...string) (int, map[string]string) {
	t.Helper()

	app := fiber.New()
	SetRouter(app)

	req := httptest.NewRequest(http.MethodPost, "/api/playlists", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, encoding := range encodings {
		req.Header.Add("Content-Encoding", encoding)
	}

	res, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}

	var payload map[string]string
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("response is not JSON: %q", raw)
	}
	return res.StatusCode, payload
}

func gzipped(t *testing.T, body []byte) []byte {
	t.Helper()

	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompressedBodyIsRejected(t *testing.T) {
	body := gzipped(t, []byte(`{}`))

	tests := []struct {
		name      string
		encodings []string
	}{
		{"gzip", []string{"gzip"}},
		{"brotli", []string{"br"}},
		{"deflate", []string{"deflate"}},
		{"unknown", []string{"zstd"}},
		{"upper case", []string{"GZIP"}},
		{"list", []string{"identity, gzip"}},
		// fiber decodes by the last header while ctx.Get reads the first one.
		{"repeated header", []string{"identity", "gzip"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, payload := post(t, body, tt.encodings...)
			if status != http.StatusUnsupportedMediaType {
				t.Fatalf("status = %d, want %d", status, http.StatusUnsupportedMediaType)
			}
			if payload["code"] != "error" || payload["error"] == "" {
				t.Errorf("payload = %v, want the shared error shape", payload)
			}
		})
	}
}

func TestPlainBodyStillReachesHandler(t *testing.T) {
	tests := []struct {
		name      string
		encodings []string
	}{
		{"no header", nil},
		{"identity", []string{"identity"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if status, _ := post(t, []byte(`{}`), tt.encodings...); status != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", status, http.StatusUnauthorized)
			}
		})
	}
}
