package wait_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/verity-bdd/verity-bdd/internal/abilities"
	"github.com/verity-bdd/verity-bdd/internal/core"
	"github.com/verity-bdd/verity-bdd/verity_abilities/wait"
	"github.com/verity-bdd/verity-bdd/verity_expectations"
)

type testActor struct{}

func (a *testActor) Context() context.Context                 { return context.Background() }
func (a *testActor) Name() string                             { return "test" }
func (a *testActor) WhoCan(_ ...abilities.Ability) core.Actor { return a }
func (a *testActor) AbilityTo(_ abilities.Ability) (abilities.Ability, error) {
	return nil, errors.New("no ability")
}
func (a *testActor) Has(_ ...core.Fact)            {}
func (a *testActor) AttemptsTo(_ ...core.Activity) {}

type staticQuestion[T any] struct{ value T }

func (q *staticQuestion[T]) AnsweredBy(_ context.Context, _ core.Actor) (T, error) {
	return q.value, nil
}
func (q *staticQuestion[T]) Description() string { return "static value" }

type readyAfterQuestion struct {
	answers int
	readyAt int
}

func (q *readyAfterQuestion) AnsweredBy(_ context.Context, _ core.Actor) (string, error) {
	q.answers++
	if q.answers >= q.readyAt {
		return "ready", nil
	}
	return "waiting", nil
}

func (q *readyAfterQuestion) Description() string { return "eventually ready" }

func TestPublicUntil_ConditionMet(t *testing.T) {
	t.Parallel()
	q := &staticQuestion[string]{value: "ready"}
	activity := wait.Until(q, verity_expectations.Equals("ready"))

	err := activity.PerformAs(context.Background(), &testActor{})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestPublicUntilReceived_DescriptionIdentifiesChannelWait(t *testing.T) {
	t.Parallel()
	activity := wait.UntilReceived(make(chan string))

	description := strings.ToLower(activity.Description())

	for _, concept := range []string{"wait", "receive", "channel"} {
		if !strings.Contains(description, concept) {
			t.Errorf("expected description to identify waiting to receive from a channel; missing %q in %q", concept, description)
		}
	}
}

func TestPublicUntilReceived_ReceivesValue(t *testing.T) {
	t.Parallel()
	ch := make(chan string, 1)
	ch <- "event"

	activity := wait.UntilReceived(ch)
	err := activity.PerformAs(context.Background(), &testActor{})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestPublicUntilReceived_TimeoutWithNoSend(t *testing.T) {
	t.Parallel()
	ch := make(chan string)
	activity := wait.UntilReceived(ch).For(50 * time.Millisecond)

	err := activity.PerformAs(context.Background(), &testActor{})

	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
}

func TestPublicUntilReceived_ClosedChannel(t *testing.T) {
	t.Parallel()
	ch := make(chan string)
	close(ch)

	activity := wait.UntilReceived(ch).For(10 * time.Second)
	err := activity.PerformAs(context.Background(), &testActor{})

	if err == nil {
		t.Fatal("expected error for closed channel, got nil")
	}
}

func TestPublicUntilReceived_ChainedFor(t *testing.T) {
	t.Parallel()
	ch := make(chan int)
	start := time.Now()
	activity := wait.UntilReceived(ch).For(50 * time.Millisecond)

	err := activity.PerformAs(context.Background(), &testActor{})
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
	if elapsed > 1*time.Second {
		t.Fatalf("For(50ms) did not shorten timeout, elapsed: %v", elapsed)
	}
}

func TestPublicUntil_ForSetsTimeout(t *testing.T) {
	t.Parallel()
	activity := wait.Until(&staticQuestion[int]{value: 0}, verity_expectations.Equals(1)).
		For(100 * time.Millisecond).
		CheckingEvery(5 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()

	err := activity.PerformAs(ctx, &testActor{})
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
	if elapsed > time.Second {
		t.Fatalf("For(100ms) did not shorten timeout, elapsed: %v", elapsed)
	}
}

func TestPublicUntil_CheckingEveryControlsPolling(t *testing.T) {
	t.Parallel()
	q := &readyAfterQuestion{readyAt: 3}
	activity := wait.Until(q, verity_expectations.Equals("ready")).
		For(time.Second).
		CheckingEvery(10 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	err := activity.PerformAs(ctx, &testActor{})

	if err != nil {
		t.Fatalf("expected condition to be polled until ready, got %v", err)
	}
	if q.answers != q.readyAt {
		t.Fatalf("expected %d polls, got %d", q.readyAt, q.answers)
	}
}

func TestPublicUntil_DefaultFailureModeContinues(t *testing.T) {
	t.Parallel()
	q := &staticQuestion[string]{value: "not ready"}

	activity := wait.Until(q, verity_expectations.Equals("ready"))

	if got := activity.FailureMode(); got != core.ErrorButContinue {
		t.Fatalf("expected ErrorButContinue, got %v", got)
	}
}

func TestPublicUntil_AndStopIfFailedIsFailFast(t *testing.T) {
	t.Parallel()
	q := &staticQuestion[string]{value: "not ready"}

	activity := wait.Until(q, verity_expectations.Equals("ready")).AndStopIfFailed()

	if got := activity.FailureMode(); got != core.FailFast {
		t.Fatalf("expected FailFast, got %v", got)
	}
}
