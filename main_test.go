package main

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// serve runs the real app on a local port and returns its address. app.Test
// reports an oversized body as a Go error, while a client sees the 413 these
// tests are about.
func serve(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	app := newApp()
	go func() { _ = app.Listener(listener) }()
	t.Cleanup(func() { _ = app.ShutdownWithTimeout(time.Second) })

	return listener.Addr().String()
}

func TestBodyAtLimitIsAccepted(t *testing.T) {
	// Padding keeps the body valid JSON at an exact size.
	const shell = `{"list":""}`
	body := `{"list":"` + strings.Repeat("a", maxBodyBytes-len(shell)) + `"}`

	res, err := http.Post("http://"+serve(t)+"/api/playlists", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer res.Body.Close()

	// No user token, so 401 means the body was accepted and parsed.
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusUnauthorized)
	}
}

// The server answers from Content-Length alone and closes the connection without
// reading the body. Sending one would race that close and fail now and then with
// a connection reset, so only the headers are sent.
func TestBodyOverLimitIsRejected(t *testing.T) {
	addr := serve(t)

	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	if _, err := fmt.Fprintf(conn,
		"POST /api/playlists HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n",
		addr, maxBodyBytes+1,
	); err != nil {
		t.Fatal(err)
	}

	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusRequestEntityTooLarge)
	}
}
