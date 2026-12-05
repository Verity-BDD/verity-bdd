package verity_test

import (
	"context"
	"testing"
	"time"

	verity "github.com/verity-bdd/verity-bdd"
	"github.com/verity-bdd/verity-bdd/verity_abilities/take_notes"
	"github.com/verity-bdd/verity-bdd/verity_abilities/wait"
	answerable "github.com/verity-bdd/verity-bdd/verity_answerable"
	ve "github.com/verity-bdd/verity-bdd/verity_expectations"
	"github.com/verity-bdd/verity-bdd/verity_expectations/ensure"
)

type failureModeTestContext struct {
	errors int
}

func (t *failureModeTestContext) Cleanup(func())        {}
func (t *failureModeTestContext) Errorf(string, ...any) { t.errors++ }
func (t *failureModeTestContext) FailNow()              { panic("FailNow called") }
func (t *failureModeTestContext) Failed() bool          { return t.errors > 0 }
func (t *failureModeTestContext) Helper()               {}
func (t *failureModeTestContext) Logf(string, ...any)   {}
func (t *failureModeTestContext) Name() string          { return "failure-mode" }

const independentCheckNote = "independent check recorded"

func recordIndependentCheck() verity.Task {
	return verity.TaskWhere(
		"#actor records the independent check",
		take_notes.TakeNoteOf(true).As(independentCheckNote),
	)
}

func TestIndependentFailedChecksContinue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		activity verity.Activity
	}{
		{
			name: "wait until",
			activity: wait.Until(answerable.ValueOf("not ready"), ve.Equals("ready")).
				For(time.Millisecond).
				CheckingEvery(time.Millisecond),
		},
		{
			name:     "ensure that",
			activity: ensure.That(answerable.ValueOf("not ready"), ve.Equals("ready")),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			testContext := &failureModeTestContext{}
			test := verity.NewVerityTest(testContext, verity.Scene{})
			defer test.Shutdown()
			actor := test.ActorCalled("Ava").WhoCan(take_notes.UsingEmptyNotepad())

			actor.AttemptsTo(
				tt.activity,
				recordIndependentCheck(),
				ensure.That(take_notes.Note[bool](independentCheckNote), ve.Equals(true)),
			)

			if testContext.errors != 1 {
				t.Fatalf("expected one recorded failure, got %d", testContext.errors)
			}
		})
	}
}

func TestWaitAndStopIfFailedStopsLaterActivities(t *testing.T) {
	t.Parallel()

	testContext := &failureModeTestContext{}
	test := verity.NewVerityTest(testContext, verity.Scene{})
	defer test.Shutdown()
	actor := test.ActorCalled("Ava").WhoCan(take_notes.UsingEmptyNotepad())

	defer func() {
		if recover() == nil {
			t.Fatal("expected fail-fast wait to call FailNow")
		}
		if _, err := take_notes.Note[bool](independentCheckNote).AnsweredBy(context.Background(), actor); err == nil {
			t.Fatal("expected fail-fast wait to stop later activity")
		}
		if testContext.errors != 1 {
			t.Fatalf("expected one recorded failure, got %d", testContext.errors)
		}
	}()

	actor.AttemptsTo(
		wait.Until(answerable.ValueOf("not ready"), ve.Equals("ready")).
			For(time.Millisecond).
			CheckingEvery(time.Millisecond).
			AndStopIfFailed(),
		recordIndependentCheck(),
	)
}

func TestEnsureAfterStopsLaterActivities(t *testing.T) {
	t.Parallel()

	testContext := &failureModeTestContext{}
	test := verity.NewVerityTest(testContext, verity.Scene{})
	defer test.Shutdown()
	actor := test.ActorCalled("Ava").WhoCan(take_notes.UsingEmptyNotepad())

	defer func() {
		if recover() == nil {
			t.Fatal("expected delayed ensure to call FailNow")
		}
		if _, err := take_notes.Note[bool](independentCheckNote).AnsweredBy(context.Background(), actor); err == nil {
			t.Fatal("expected delayed ensure to stop later activity")
		}
		if testContext.errors != 1 {
			t.Fatalf("expected one recorded failure, got %d", testContext.errors)
		}
	}()

	actor.AttemptsTo(
		ensure.That(answerable.ValueOf("not ready"), ve.Equals("ready")).After(0),
		recordIndependentCheck(),
	)
}
