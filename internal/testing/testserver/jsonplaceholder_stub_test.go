package testserver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"testing"
)

func TestJSONPlaceholderStubSupportsRequiredEndpoints(t *testing.T) {
	t.Parallel()
	baseURL := StartJSONPlaceholderStub(t)

	assertStatusAndBodyContains(t, http.MethodGet, baseURL+"/posts", nil, http.StatusOK, "title")
	assertStatusAndBodyContains(t, http.MethodGet, baseURL+"/posts/1", nil, http.StatusOK, "sunt aut facere")
	assertStatusAndBodyContains(t, http.MethodGet, baseURL+"/posts/2", nil, http.StatusOK, "title")
	assertStatusAndBodyContains(t, http.MethodGet, baseURL+"/users", nil, http.StatusOK, "email")

	postBody := map[string]any{
		"title":  "Test Post",
		"body":   "Test body",
		"userId": 1,
	}
	bodyJSON, err := json.Marshal(postBody)
	if err != nil {
		t.Fatalf("marshal request body: %v", err)
	}

	assertStatusAndBodyContains(t, http.MethodPost, baseURL+"/posts", bytes.NewReader(bodyJSON), http.StatusCreated, "Test Post")
	assertStatusAndBodyContains(t, http.MethodPost, baseURL+"/posts", bytes.NewReader(bodyJSON), http.StatusCreated, "userId")
}

func TestJSONPlaceholderStubRoutesByMethodAndPath(t *testing.T) {
	t.Parallel()
	baseURL := StartJSONPlaceholderStub(t)

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "post to individual post", method: http.MethodPost, path: "/posts/1"},
		{name: "post to second individual post", method: http.MethodPost, path: "/posts/2"},
		{name: "post to users", method: http.MethodPost, path: "/users"},
		{name: "get unknown path", method: http.MethodGet, path: "/unknown"},
		{name: "post unknown path", method: http.MethodPost, path: "/unknown"},
		{name: "delete posts", method: http.MethodDelete, path: "/posts"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertStatusAndBodyContains(t, test.method, baseURL+test.path, bytes.NewBufferString(`{}`), http.StatusNotFound, "404 page not found")
		})
	}
}

func TestJSONPlaceholderStubReturnsJSONContentType(t *testing.T) {
	t.Parallel()
	baseURL := StartJSONPlaceholderStub(t)

	resp := doRequest(t, http.MethodGet, baseURL+"/posts", nil)
	if got, want := resp.Header.Get("Content-Type"), "application/json; charset=utf-8"; got != want {
		t.Fatalf("expected Content-Type %q, got %q", want, got)
	}
}

func TestJSONPlaceholderStubRejectsMalformedJSON(t *testing.T) {
	t.Parallel()
	baseURL := StartJSONPlaceholderStub(t)

	assertStatusAndBodyContains(t, http.MethodPost, baseURL+"/posts", bytes.NewBufferString(`{`), http.StatusBadRequest, `{"error":"invalid json"}`)
}

func TestJSONPlaceholderStubRejectsUnreadableRequestBody(t *testing.T) {
	t.Parallel()
	baseURL := StartJSONPlaceholderStub(t)
	stubURL, err := url.Parse(baseURL)
	if err != nil {
		t.Fatalf("parse stub URL: %v", err)
	}

	conn, err := net.Dial("tcp", stubURL.Host)
	if err != nil {
		t.Fatalf("connect to stub: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	if _, err := fmt.Fprintf(conn, "POST /posts HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: 10\r\nConnection: close\r\n\r\n{", stubURL.Host); err != nil {
		t.Fatalf("write truncated request: %v", err)
	}
	tcpConn, ok := conn.(*net.TCPConn)
	if !ok {
		t.Fatal("expected TCP connection")
	}
	if err := tcpConn.CloseWrite(); err != nil {
		t.Fatalf("close request stream: %v", err)
	}

	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodPost})
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	if !bytes.Contains(body, []byte(`{"error":"failed to read body"}`)) {
		t.Fatalf("expected body-read error, got %s", body)
	}
}

func TestJSONPlaceholderStubAssignsCreatedPostID(t *testing.T) {
	t.Parallel()
	baseURL := StartJSONPlaceholderStub(t)

	resp := doRequest(t, http.MethodPost, baseURL+"/posts", bytes.NewBufferString(`{"title":"Test Post"}`))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, resp.StatusCode)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	if got, want := payload["id"], float64(101); got != want {
		t.Fatalf("expected created ID %v, got %v", want, got)
	}
}

func TestJSONPlaceholderStubRegistersServerCleanup(t *testing.T) {
	t.Parallel()
	var baseURL string
	t.Run("server lifetime", func(t *testing.T) {
		baseURL = StartJSONPlaceholderStub(t)
		resp := doRequest(t, http.MethodGet, baseURL+"/posts", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected status %d, got %d", http.StatusOK, resp.StatusCode)
		}
	})

	resp, err := http.Get(baseURL)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected server to be closed after test cleanup")
	}
}

func assertStatusAndBodyContains(t *testing.T, method string, url string, body io.Reader, expectedStatus int, expectedBodyPart string) {
	t.Helper()
	resp := doRequest(t, method, url, body)

	if resp.StatusCode != expectedStatus {
		t.Fatalf("expected status %d, got %d", expectedStatus, resp.StatusCode)
	}

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}

	if !bytes.Contains(responseBody, []byte(expectedBodyPart)) {
		t.Fatalf("expected response body to contain %q, got %s", expectedBodyPart, string(responseBody))
	}
}

func doRequest(t *testing.T, method string, url string, body io.Reader) *http.Response {
	t.Helper()

	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	t.Cleanup(func() {
		_ = resp.Body.Close()
	})
	return resp
}
