package main

import (
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// serve runs the real app on a local port. app.Test reports an oversized body
// as a Go error, while a client sees the 413 this test is about.
func serve(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	app := newApp()
	go func() { _ = app.Listener(listener) }()
	t.Cleanup(func() { _ = app.ShutdownWithTimeout(time.Second) })

	return "http://" + listener.Addr().String()
}

func TestBodyLimit(t *testing.T) {
	base := serve(t)

	// Padding keeps the body valid JSON at an exact size.
	body := func(size int) string {
		const shell = `{"list":""}`
		return `{"list":"` + strings.Repeat("a", size-len(shell)) + `"}`
	}

	tests := []struct {
		name string
		size int
		want int
	}{
		// No user token, so 401 means the body was accepted and parsed.
		{"at the limit", maxBodyBytes, http.StatusUnauthorized},
		{"over the limit", maxBodyBytes + 1, http.StatusRequestEntityTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := http.Post(base+"/api/playlists", "application/json", strings.NewReader(body(tt.size)))
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			defer res.Body.Close()

			if res.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.want)
			}
		})
	}
}
