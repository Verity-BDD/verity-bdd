package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestQuestionsErrorWhenNoResponse(t *testing.T) {
	t.Parallel()
	ab := Using(http.DefaultClient)
	actor := newStubActor("no-response", context.Background(), ab)

	tests := map[string]func() error{
		"status": func() error {
			_, err := LastResponseStatusQ.AnsweredBy(context.Background(), actor)
			return err
		},
		"body": func() error {
			_, err := LastResponseBodyQ.AnsweredBy(context.Background(), actor)
			return err
		},
		"header": func() error {
			_, err := LastResponseHeader("X-Test").AnsweredBy(context.Background(), actor)
			return err
		},
		"JSON body": func() error {
			_, err := NewResponseBodyAsJSON[map[string]any]().AnsweredBy(context.Background(), actor)
			return err
		},
		"JSON path": func() error {
			_, err := LastResponseBodyAtJSONPath("message").AnsweredBy(context.Background(), actor)
			return err
		},
	}

	for name, ask := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := ask()
			if err == nil || !strings.Contains(err.Error(), "no response available") {
				t.Fatalf("expected no-response error, got %v", err)
			}
		})
	}
}

func TestLastResponseBodyCanBeReadMultipleTimes(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello"))
	}))
	t.Cleanup(server.Close)

	ab := Using(server.Client())
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	resp, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	defer resp.Body.Close()

	actor := newStubActor("reader", context.Background(), ab)
	body1, err := LastResponseBodyQ.AnsweredBy(context.Background(), actor)
	if err != nil {
		t.Fatalf("first read failed: %v", err)
	}
	body2, err := LastResponseBodyQ.AnsweredBy(context.Background(), actor)
	if err != nil {
		t.Fatalf("second read failed: %v", err)
	}

	if body1 != "hello" || body2 != "hello" {
		t.Fatalf("expected consistent body, got %q and %q", body1, body2)
	}
}

func TestResponseBodyAsJSON(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte(`{"message":"ok"}`))
		case "/bad":
			_, _ = w.Write([]byte("not json"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	ab := Using(server.Client())
	actor := newStubActor("json", context.Background(), ab)

	requestJSON := func(path string) {
		req, err := http.NewRequest(http.MethodGet, server.URL+path, nil)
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
	}

	requestJSON("/ok")
	answer, err := NewResponseBodyAsJSON[map[string]string]().AnsweredBy(context.Background(), actor)
	if err != nil {
		t.Fatalf("expected JSON parse to succeed, got error: %v", err)
	}
	if answer["message"] != "ok" {
		t.Fatalf("unexpected JSON message: %v", answer)
	}

	requestJSON("/bad")
	if _, err := NewResponseBodyAsJSON[map[string]string]().AnsweredBy(context.Background(), actor); err == nil {
		t.Fatalf("expected error for invalid JSON body")
	}
}

func TestJSONPathTraversal(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"user":{"emails":["a@example.com","b@example.com"]},"items":[{"id":1},{"id":2}]}`))
	}))
	t.Cleanup(server.Close)

	ab := Using(server.Client())
	actor := newStubActor("jsonpath", context.Background(), ab)
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}

	resp, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("SendRequest returned error: %v", err)
	}
	defer resp.Body.Close()

	email, err := LastResponseBodyAtJSONPath("user.emails.1").AnsweredBy(context.Background(), actor)
	if err != nil {
		t.Fatalf("expected email path to succeed: %v", err)
	}
	if email != "b@example.com" {
		t.Fatalf("unexpected email value: %v", email)
	}

	ids, err := LastResponseBodyAtJSONPath("items.*.id").AnsweredBy(context.Background(), actor)
	if err != nil {
		t.Fatalf("expected wildcard path to succeed: %v", err)
	}

	expected := []any{float64(1), float64(2)}
	if !reflect.DeepEqual(ids, expected) {
		t.Fatalf("unexpected ids result: %#v", ids)
	}

	if _, err := LastResponseBodyAtJSONPath("user.emails.5").AnsweredBy(context.Background(), actor); err == nil {
		t.Fatalf("expected out-of-bounds error")
	}
	if _, err := LastResponseBodyAtJSONPath("user.unknown").AnsweredBy(context.Background(), actor); err == nil {
		t.Fatalf("expected unknown path error")
	}
}

func TestResponseQuestionsRequireCallAnAPIAbility(t *testing.T) {
	t.Parallel()
	actor := newStubActor("without-api", context.Background())

	tests := map[string]func() error{
		"status": func() error {
			_, err := LastResponseStatusQ.AnsweredBy(context.Background(), actor)
			return err
		},
		"body": func() error {
			_, err := LastResponseBodyQ.AnsweredBy(context.Background(), actor)
			return err
		},
		"header": func() error {
			_, err := LastResponseHeader("X-Test").AnsweredBy(context.Background(), actor)
			return err
		},
		"JSON body": func() error {
			_, err := NewResponseBodyAsJSON[map[string]any]().AnsweredBy(context.Background(), actor)
			return err
		},
		"JSON path": func() error {
			_, err := LastResponseBodyAtJSONPath("message").AnsweredBy(context.Background(), actor)
			return err
		},
	}

	for name, ask := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := ask()
			if err == nil || !strings.Contains(err.Error(), "actor does not have the ability to call an API") {
				t.Fatalf("expected missing-ability error, got %v", err)
			}
		})
	}
}

func TestResponseBodyQuestionsReportReadErrors(t *testing.T) {
	t.Parallel()
	readErr := errors.New("response body read failed")

	tests := map[string]func(*stubActor) error{
		"body": func(actor *stubActor) error {
			_, err := LastResponseBodyQ.AnsweredBy(context.Background(), actor)
			return err
		},
		"JSON body": func(actor *stubActor) error {
			_, err := NewResponseBodyAsJSON[map[string]any]().AnsweredBy(context.Background(), actor)
			return err
		},
		"JSON path": func(actor *stubActor) error {
			_, err := LastResponseBodyAtJSONPath("message").AnsweredBy(context.Background(), actor)
			return err
		},
	}

	for name, ask := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			actor := newActorWithResponse(t, &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       &errorReadCloser{err: readErr},
			})

			if err := ask(actor); !errors.Is(err, readErr) {
				t.Fatalf("expected wrapped response read error, got %v", err)
			}
		})
	}
}

func TestQuestionDescriptions(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		actual string
		want   string
	}{
		"status": {actual: LastResponseStatusQ.Description(), want: "the last response status code"},
		"body":   {actual: LastResponseBodyQ.Description(), want: "the last response body"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if test.actual != test.want {
				t.Fatalf("expected description %q, got %q", test.want, test.actual)
			}
		})
	}
}

func TestLastResponseHeaderReturnsRequestedHeader(t *testing.T) {
	t.Parallel()
	actor := newActorWithResponse(t, &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"X-Request-Id": []string{"request-42"}},
		Body:       io.NopCloser(strings.NewReader("")),
	})

	answer, err := LastResponseHeader("X-Request-ID").AnsweredBy(context.Background(), actor)
	if err != nil {
		t.Fatalf("expected header question to succeed: %v", err)
	}
	if answer != "request-42" {
		t.Fatalf("expected requested header value, got %q", answer)
	}
}

func TestJSONPathReportsInvalidJSON(t *testing.T) {
	t.Parallel()
	actor := newActorWithResponse(t, &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("not JSON")),
	})

	if _, err := LastResponseBodyAtJSONPath("message").AnsweredBy(context.Background(), actor); err == nil ||
		!strings.Contains(err.Error(), "failed to parse JSON response") {
		t.Fatalf("expected invalid-JSON error, got %v", err)
	}
}

func TestJSONPathArrayIndexBoundaries(t *testing.T) {
	t.Parallel()
	actor := newActorWithResponse(t, &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"items":[{"id":1},{"id":2}]}`)),
	})

	firstID, err := LastResponseBodyAtJSONPath("items.0.id").AnsweredBy(context.Background(), actor)
	if err != nil {
		t.Fatalf("expected zero index to succeed: %v", err)
	}
	if firstID != float64(1) {
		t.Fatalf("expected first item ID, got %#v", firstID)
	}

	// These subtests intentionally share the response body and therefore run serially.
	for _, path := range []string{"items.invalid", "items.-1", "items.2"} { //nolint:paralleltest
		t.Run(path, func(t *testing.T) {
			if _, err := LastResponseBodyAtJSONPath(path).AnsweredBy(context.Background(), actor); err == nil {
				t.Fatalf("expected path %q to return an index error", path)
			}
		})
	}
}

type errorReadCloser struct {
	err error
}

func (r *errorReadCloser) Read([]byte) (int, error) {
	return 0, r.err
}

func (r *errorReadCloser) Close() error {
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func newActorWithResponse(t *testing.T, response *http.Response) *stubActor {
	t.Helper()

	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return response, nil
	})}
	ab := Using(client)
	req, err := http.NewRequest(http.MethodGet, "http://example.test", nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}
	resp, err := ab.SendRequest(req, context.Background())
	if err != nil {
		t.Fatalf("failed to store response: %v", err)
	}
	t.Cleanup(func() {
		_ = resp.Body.Close()
	})

	return newStubActor("response-reader", context.Background(), ab)
}
