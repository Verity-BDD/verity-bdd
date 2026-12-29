package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/verity-bdd/verity-bdd/internal/abilities"
	"github.com/verity-bdd/verity-bdd/internal/core"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type trackingBody struct {
	closed bool
}

func (b *trackingBody) Read(_ []byte) (int, error) {
	return 0, io.EOF
}

func (b *trackingBody) Close() error {
	b.closed = true
	return nil
}

type stubActor struct {
	name      string
	ctx       context.Context
	abilities []abilities.Ability
}

func newStubActor(name string, ctx context.Context, abilities ...abilities.Ability) *stubActor {
	return &stubActor{name: name, ctx: ctx, abilities: abilities}
}

func (a *stubActor) Name() string { return a.name }

func (a *stubActor) Context() context.Context { return a.ctx }

func (a *stubActor) WhoCan(abilities ...abilities.Ability) core.Actor {
	a.abilities = append(a.abilities, abilities...)
	return a
}

func (a *stubActor) AbilityTo(target abilities.Ability) (abilities.Ability, error) {
	for _, ability := range a.abilities {
		if fmt.Sprintf("%T", ability) == fmt.Sprintf("%T", target) {
			return ability, nil
		}
	}
	return nil, fmt.Errorf("actor '%s' can't %s. Did you give them the ability?", a.name, core.AbilityName(target))
}

func (a *stubActor) Has(_ ...core.Fact) {}

func (a *stubActor) AttemptsTo(activities ...core.Activity) {
	for _, activity := range activities {
		_ = activity.PerformAs(a.ctx, a)
	}
}

func TestSendRequestStoresLastResponse(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(server.Close)

	ab := Using(server.Client())
	req, err := http.NewRequest(http.MethodGet, server.URL+"/ping", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	resp, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	t.Cleanup(func() {
		_ = resp.Body.Close()
	})

	last := ab.LastResponse()
	if last != resp {
		t.Fatalf("expected stored response to match returned response")
	}
	if last.StatusCode != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, last.StatusCode)
	}
}

func TestSendRequestResolvesRelativeURLWithBase(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hello" {
			t.Fatalf("expected path /hello, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	ab := Using(server.Client())
	if err := ab.SetBaseURL(server.URL); err != nil {
		t.Fatalf("SetBaseURL returned error: %v", err)
	}

	req, err := http.NewRequest(http.MethodGet, "/hello", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	resp, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	defer resp.Body.Close()
}

func TestSendRequestReturnsInvalidStoredBaseURLError(t *testing.T) {
	t.Parallel()
	ab := &callAnAPI{
		client:  http.DefaultClient,
		baseURL: "://bad",
	}
	req, err := http.NewRequest(http.MethodGet, "/relative", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	resp, err := ab.SendRequest(req, context.Background())
	if err == nil {
		t.Fatal("expected invalid stored base URL to fail")
	}
	if resp != nil {
		t.Fatalf("expected no response for invalid stored base URL, got %#v", resp)
	}
	if !strings.Contains(err.Error(), "invalid base URL") {
		t.Fatalf("expected invalid base URL error, got %v", err)
	}
}

func TestUsingNilUsesDefaultHTTPClient(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	resp, err := Using(nil).SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, resp.StatusCode)
	}
}

func TestUsingPreservesProvidedHTTPClient(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(server.Close)

	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNoContent,
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})}
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	resp, err := Using(client).SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected provided client response status %d, got %d", http.StatusNoContent, resp.StatusCode)
	}
}

func TestSendRequestForwardsAbsoluteURLWithoutResolvingAgainstBase(t *testing.T) {
	t.Parallel()
	var transportedURL *url.URL
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		transportedURL = req.URL
		return &http.Response{
			StatusCode: http.StatusNoContent,
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})}
	ab := Using(client)
	if err := ab.SetBaseURL("https://base.example/api/"); err != nil {
		t.Fatalf("SetBaseURL returned error: %v", err)
	}
	req, err := http.NewRequest(http.MethodGet, "https://target.example/resource", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}
	originalURL := req.URL

	resp, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	if transportedURL != originalURL {
		t.Fatal("expected absolute request URL to be forwarded without replacement")
	}
}

func TestSendRequestPassesContextToTransport(t *testing.T) {
	t.Parallel()
	type contextKey struct{}
	want := "request context"
	var got any
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		got = req.Context().Value(contextKey{})
		return &http.Response{
			StatusCode: http.StatusNoContent,
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})}
	req, err := http.NewRequest(http.MethodGet, "https://example.test", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}
	ctx := context.WithValue(context.Background(), contextKey{}, want)

	resp, err := Using(client).SendRequest(req, ctx)
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	if got != want {
		t.Fatalf("expected transport context value %q, got %v", want, got)
	}
}

func TestSendRequestReturnsTransportErrors(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("transport failed")
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, wantErr
	})}
	req, err := http.NewRequest(http.MethodGet, "https://example.test", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	resp, err := Using(client).SendRequest(req, context.Background())
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped transport error, got %v", err)
	}
	if resp != nil {
		t.Fatalf("expected no response when transport fails, got %#v", resp)
	}
}

func TestSendRequestWithoutBaseURLLeavesRelativeURLForClientValidation(t *testing.T) {
	t.Parallel()
	req, err := http.NewRequest(http.MethodGet, "/relative", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	_, err = Using(http.DefaultClient).SendRequest(req, context.Background())
	if err == nil {
		t.Fatal("expected relative URL without a base URL to fail")
	}
	if !strings.Contains(err.Error(), "HTTP request failed") {
		t.Fatalf("expected client validation error to be wrapped, got %v", err)
	}
}

func TestSendRequestWithNilURLReturnsClientValidationError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		baseURL string
	}{
		{name: "without base URL"},
		{name: "with base URL", baseURL: "https://base.example"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ab := Using(http.DefaultClient)
			if tt.baseURL != "" {
				if err := ab.SetBaseURL(tt.baseURL); err != nil {
					t.Fatalf("SetBaseURL returned error: %v", err)
				}
			}
			req := &http.Request{Method: http.MethodGet}

			_, err := ab.SendRequest(req, context.Background())
			if err == nil {
				t.Fatal("expected nil request URL to fail")
			}
			if !strings.Contains(err.Error(), "HTTP request failed") {
				t.Fatalf("expected client validation error to be wrapped, got %v", err)
			}
		})
	}
}

func TestSendRequestClosesPreviousResponseBody(t *testing.T) {
	t.Parallel()
	firstBody := &trackingBody{}
	secondBody := &trackingBody{}
	bodies := []io.ReadCloser{firstBody, secondBody}
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		body := bodies[0]
		bodies = bodies[1:]
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})}
	ab := Using(client)

	for range 2 {
		req, err := http.NewRequest(http.MethodGet, "https://example.test", nil)
		if err != nil {
			t.Fatalf("failed to build request: %v", err)
		}
		if _, err := ab.SendRequest(req, context.Background()); err != nil {
			t.Fatalf("SendRequest returned error: %v", err)
		}
	}
	t.Cleanup(func() { _ = secondBody.Close() })

	if !firstBody.closed {
		t.Fatal("expected previous response body to be closed")
	}
}

func TestSendRequestHandlesPreviousResponseWithNilBody(t *testing.T) {
	t.Parallel()
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNoContent,
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})}
	ab := Using(client)
	req, err := http.NewRequest(http.MethodGet, "https://example.test/first", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}
	first, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("first SendRequest returned error: %v", err)
	}
	if err := first.Body.Close(); err != nil {
		t.Fatalf("failed to close first response body: %v", err)
	}
	first.Body = nil

	req, err = http.NewRequest(http.MethodGet, "https://example.test/second", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}
	second, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("second SendRequest returned error: %v", err)
	}
	t.Cleanup(func() { _ = second.Body.Close() })
}

func TestCallAnApiAtResolvesRelativeURL(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/path" {
			t.Fatalf("expected path /path, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	ab := CallAnApiAt(server.URL)
	req, err := http.NewRequest(http.MethodGet, "/path", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	resp, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	defer resp.Body.Close()
}

func TestSetBaseURLRejectsInvalidURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		baseURL string
	}{
		{name: "malformed URL", baseURL: "://bad"},
		{name: "missing scheme and host", baseURL: "example.com"},
		{name: "missing scheme", baseURL: "//example.com"},
		{name: "missing host", baseURL: "https:"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ab := Using(http.DefaultClient)
			if err := ab.SetBaseURL(tt.baseURL); err == nil {
				t.Fatalf("expected error for base URL %q", tt.baseURL)
			}
		})
	}
}

func TestCallAnApiAtPanicsOnInvalidBaseURL(t *testing.T) {
	t.Parallel()
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("expected panic for invalid base URL")
		}
	}()

	_ = CallAnApiAt("://bad")
}

func TestLastResponseIsSafeForConcurrentSendRequest(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(server.Close)

	ab := Using(server.Client())
	if err := ab.SetBaseURL(server.URL); err != nil {
		t.Fatalf("SetBaseURL returned error: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequest(http.MethodGet, "/concurrent", nil)
			if err != nil {
				t.Errorf("failed to build request: %v", err)
				return
			}
			resp, err := ab.SendRequest(req, context.Background())
			if err != nil {
				t.Errorf("SendRequest returned error: %v", err)
				return
			}
			_ = resp.Body.Close()
		}()
	}

	wg.Wait()

	last := ab.LastResponse()
	if last == nil {
		t.Fatalf("expected last response to be stored")
	}
	if last.StatusCode != http.StatusAccepted {
		t.Fatalf("expected status %d, got %d", http.StatusAccepted, last.StatusCode)
	}
}
