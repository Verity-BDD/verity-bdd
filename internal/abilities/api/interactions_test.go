package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type unsupportedJSONBody struct {
	Value chan int
}

func (unsupportedJSONBody) String() string {
	return "fallback-body"
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRequestBuilderAppliesHeadersAndBodies(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-One"); got != "1" {
			t.Fatalf("expected X-One header to be 1, got %s", got)
		}
		if got := r.Header.Get("X-Two"); got != "two" {
			t.Fatalf("expected X-Two header to be two, got %s", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("expected Content-Type application/json, got %s", got)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"name":"tester"}` {
			t.Fatalf("unexpected body: %s", string(body))
		}
	}))
	t.Cleanup(server.Close)

	builder := RequestFor(http.MethodPost, server.URL)
	builder.WithHeader("X-One", "1").WithHeaders(map[string]string{"X-Two": "two"})
	if err := builder.WithJSONBody(map[string]string{"name": "tester"}); err != nil {
		t.Fatalf("WithJSONBody returned error: %v", err)
	}

	req, err := builder.Build()
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	ab := Using(server.Client())
	resp, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestBuilderWithSetsBody(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "" {
			t.Fatalf("expected no Content-Type set for generic With body")
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != "raw-body" {
			t.Fatalf("unexpected body: %s", string(body))
		}
	}))
	t.Cleanup(server.Close)

	builder := RequestFor(http.MethodPost, server.URL)
	builder.With("raw-body")

	req, err := builder.Build()
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	ab := Using(server.Client())
	resp, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestActivityWithNilBuilderReturnsError(t *testing.T) {
	t.Parallel()
	activity := &RequestActivity{}
	actor := newStubActor("nil-builder", context.Background())

	err := activity.PerformAs(context.Background(), actor)
	if err == nil {
		t.Fatalf("expected error for nil builder")
	}
	if err.Error() != "request builder is nil" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSendRequestPerformAsRequiresAbility(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	interaction := &sendRequest{request: req}
	actor := newStubActor("no-ability", context.Background())

	err = interaction.PerformAs(context.Background(), actor)
	if err == nil {
		t.Fatalf("expected error when actor lacks ability")
	}
	if err.Error() == "" {
		t.Fatalf("expected meaningful error, got empty string")
	}
}

func TestRequestActivityDescriptionWithoutBuilder(t *testing.T) {
	t.Parallel()

	activity := &RequestActivity{}

	if got, want := activity.Description(), "#actor sends an HTTP request"; got != want {
		t.Fatalf("Description() = %q, want %q", got, want)
	}
}

func TestRequestBuilderBuildReportsInvalidRequest(t *testing.T) {
	t.Parallel()

	req, err := RequestFor("invalid\nmethod", "https://example.com").Build()

	if err == nil {
		t.Fatal("Build() error = nil, want an invalid-method error")
	}
	if req != nil {
		t.Fatalf("Build() request = %#v, want nil", req)
	}
	if !strings.Contains(err.Error(), "failed to create request") {
		t.Fatalf("Build() error = %q, want request-creation context", err)
	}
}

func TestRequestActivityPropagatesBuildFailure(t *testing.T) {
	t.Parallel()

	activity := SendGetRequest("://invalid-url")
	actor := newStubActor("invalid-request", context.Background())

	err := activity.PerformAs(context.Background(), actor)
	if err == nil {
		t.Fatal("PerformAs() error = nil, want a request-build error")
	}
	if !strings.Contains(err.Error(), "failed to build request") {
		t.Fatalf("PerformAs() error = %q, want request-build context", err)
	}
}

func TestRequestBuilderWithNilLeavesBodyUnchanged(t *testing.T) {
	t.Parallel()

	builder := RequestFor(http.MethodPost, "https://example.com").With("original-body")
	if got := builder.With(nil); got != builder {
		t.Fatalf("With(nil) returned %p, want builder %p", got, builder)
	}

	req, err := builder.Build()
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("reading request body: %v", err)
	}
	if got, want := string(body), "original-body"; got != want {
		t.Fatalf("request body = %q, want %q", got, want)
	}
	if got := req.Header.Get("Content-Type"); got != "" {
		t.Fatalf("Content-Type = %q, want empty", got)
	}
}

func TestRequestBuilderWithFallsBackWhenJSONMarshalingFails(t *testing.T) {
	t.Parallel()

	builder := RequestFor(http.MethodPost, "https://example.com")
	if got := builder.With(unsupportedJSONBody{Value: make(chan int)}); got != builder {
		t.Fatalf("With() returned %p, want builder %p", got, builder)
	}

	req, err := builder.Build()
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("reading request body: %v", err)
	}
	if got, want := string(body), "fallback-body"; got != want {
		t.Fatalf("request body = %q, want %q", got, want)
	}
	if got := req.Header.Get("Content-Type"); got != "" {
		t.Fatalf("Content-Type = %q, want empty", got)
	}
}

func TestRequestBuilderWithJSONValuePreservesHeaders(t *testing.T) {
	t.Parallel()

	builder := RequestFor(http.MethodPost, "https://example.com").WithHeader("X-Trace", "trace-id")
	if got := builder.With(map[string]string{"name": "tester"}); got != builder {
		t.Fatalf("With() returned %p, want builder %p", got, builder)
	}

	req, err := builder.Build()
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}
	if got, want := req.Header.Get("X-Trace"), "trace-id"; got != want {
		t.Fatalf("X-Trace = %q, want %q", got, want)
	}
	if got, want := req.Header.Get("Content-Type"), "application/json"; got != want {
		t.Fatalf("Content-Type = %q, want %q", got, want)
	}
}

func TestZeroValueRequestBuilderAcceptsJSONBodies(t *testing.T) {
	t.Parallel()

	var builder RequestBuilder
	if got := builder.With(map[string]string{"source": "With"}); got != &builder {
		t.Fatalf("With() returned %p, want builder %p", got, &builder)
	}

	req, err := builder.Build()
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}
	if got, want := req.Header.Get("Content-Type"), "application/json"; got != want {
		t.Fatalf("Content-Type = %q, want %q", got, want)
	}

	var explicitBuilder RequestBuilder
	if err := explicitBuilder.WithJSONBody(map[string]string{"source": "WithJSONBody"}); err != nil {
		t.Fatalf("WithJSONBody() returned error: %v", err)
	}
	req, err = explicitBuilder.Build()
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}
	if got, want := req.Header.Get("Content-Type"), "application/json"; got != want {
		t.Fatalf("Content-Type = %q, want %q", got, want)
	}
}

func TestRequestBuilderWithHeadersReturnsBuilder(t *testing.T) {
	t.Parallel()

	builder := RequestFor(http.MethodGet, "https://example.com")
	if got := builder.WithHeaders(map[string]string{"X-Trace": "trace-id"}); got != builder {
		t.Fatalf("WithHeaders() returned %p, want builder %p", got, builder)
	}
}

func TestRequestBuilderWithJSONBodyReportsMarshalFailure(t *testing.T) {
	t.Parallel()

	builder := RequestFor(http.MethodPost, "https://example.com").With("original-body")
	err := builder.WithJSONBody(make(chan int))

	if err == nil {
		t.Fatal("WithJSONBody() error = nil, want a JSON marshal error")
	}
	if !strings.Contains(err.Error(), "failed to marshal JSON body") {
		t.Fatalf("WithJSONBody() error = %q, want JSON-marshal context", err)
	}
}

func TestSendRequestPerformAsRejectsNilRequest(t *testing.T) {
	t.Parallel()

	actor := newStubActor("nil-request", context.Background())
	err := a(nil).PerformAs(context.Background(), actor)

	if err == nil {
		t.Fatal("PerformAs() error = nil, want a nil-request error")
	}
	if got, want := err.Error(), "request is nil"; got != want {
		t.Fatalf("PerformAs() error = %q, want %q", got, want)
	}
}

func TestRequestActivityPropagatesSendFailure(t *testing.T) {
	t.Parallel()

	sendErr := errors.New("transport failed")
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, sendErr
	})}
	actor := newStubActor("failed-request", context.Background(), Using(client))

	err := SendGetRequest("https://example.com").PerformAs(context.Background(), actor)
	if err == nil {
		t.Fatal("PerformAs() error = nil, want a send error")
	}
	if !errors.Is(err, sendErr) {
		t.Fatalf("PerformAs() error = %v, want wrapped transport error", err)
	}
	if !strings.Contains(err.Error(), "failed to send request") {
		t.Fatalf("PerformAs() error = %q, want send-failure context", err)
	}
}
