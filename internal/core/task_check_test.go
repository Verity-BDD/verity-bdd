package core_test

import (
	"context"
	"errors"
	"testing"

	"github.com/verity-bdd/verity-bdd/internal/core"
)

func TestTaskStopsAfterFailureAndWrapsItsCause(t *testing.T) {
	t.Parallel()

	cause := errors.New("inventory unavailable")
	var performed []string
	record := func(description string, result error) core.Interaction {
		return core.Do(description, func(context.Context, core.Actor) error {
			performed = append(performed, description)
			return result
		})
	}
	task := core.TaskWhere("places order",
		record("reserves inventory", cause),
		record("charges customer", nil),
	)

	err := task.PerformAs(context.Background(), nil)

	if !errors.Is(err, cause) {
		t.Fatalf("task error = %v, want wrapped cause %v", err, cause)
	}
	if got, want := err.Error(), "task 'places order' failed during activity 'reserves inventory': inventory unavailable"; got != want {
		t.Fatalf("task error = %q, want %q", got, want)
	}
	if got, want := performed, []string{"reserves inventory"}; !equalDescriptions(got, want) {
		t.Fatalf("performed activities = %v, want %v", got, want)
	}
}

func TestCheckWhetherDescribesItsQuestion(t *testing.T) {
	t.Parallel()

	check := core.CheckWhether(core.QuestionAbout("the account is active", func(context.Context, core.Actor) (bool, error) {
		return true, nil
	}))

	if got, want := check.Description(), "checks whether the account is active"; got != want {
		t.Fatalf("check description = %q, want %q", got, want)
	}
}

func TestCheckWhetherReturnsQuestionErrorWithoutRunningEitherBranch(t *testing.T) {
	t.Parallel()

	cause := errors.New("account service unavailable")
	var performed []string
	record := func(description string) core.Interaction {
		return core.Do(description, func(context.Context, core.Actor) error {
			performed = append(performed, description)
			return nil
		})
	}
	check := core.CheckWhether(core.QuestionAbout("the account is active", func(context.Context, core.Actor) (bool, error) {
		return false, cause
	})).
		AndIfSo(record("opens dashboard")).
		Otherwise(record("shows sign-in"))

	err := check.PerformAs(context.Background(), nil)

	if !errors.Is(err, cause) {
		t.Fatalf("check error = %v, want wrapped cause %v", err, cause)
	}
	if got, want := err.Error(), "answer condition question \"the account is active\": account service unavailable"; got != want {
		t.Fatalf("check error = %q, want %q", got, want)
	}
	if len(performed) != 0 {
		t.Fatalf("performed activities = %v, want none", performed)
	}
}

func TestCheckWhetherSelectsTheMatchingBranch(t *testing.T) {
	t.Parallel()

	for _, answer := range []bool{true, false} {
		answer := answer
		t.Run(map[bool]string{true: "true", false: "false"}[answer], func(t *testing.T) {
			t.Parallel()

			var performed []string
			record := func(description string) core.Interaction {
				return core.Do(description, func(context.Context, core.Actor) error {
					performed = append(performed, description)
					return nil
				})
			}
			check := core.CheckWhether(core.QuestionAbout("the account is active", func(context.Context, core.Actor) (bool, error) {
				return answer, nil
			})).
				AndIfSo(record("opens dashboard")).
				Otherwise(record("shows sign-in"))

			if err := check.PerformAs(context.Background(), nil); err != nil {
				t.Fatalf("perform check: %v", err)
			}

			want := map[bool][]string{
				true:  {"opens dashboard"},
				false: {"shows sign-in"},
			}[answer]
			if !equalDescriptions(performed, want) {
				t.Fatalf("performed activities = %v, want %v", performed, want)
			}
		})
	}
}

func TestCheckWhetherStopsSelectedBranchAfterFailureAndWrapsItsCause(t *testing.T) {
	t.Parallel()

	cause := errors.New("dashboard unavailable")
	var performed []string
	record := func(description string, result error) core.Interaction {
		return core.Do(description, func(context.Context, core.Actor) error {
			performed = append(performed, description)
			return result
		})
	}
	check := core.CheckWhether(core.QuestionAbout("the account is active", func(context.Context, core.Actor) (bool, error) {
		return true, nil
	})).
		AndIfSo(
			record("opens dashboard", cause),
			record("loads notifications", nil),
		).
		Otherwise(record("shows sign-in", nil))

	err := check.PerformAs(context.Background(), nil)

	if !errors.Is(err, cause) {
		t.Fatalf("check error = %v, want wrapped cause %v", err, cause)
	}
	if got, want := err.Error(), "condition \"the account is active\" failed during activity \"opens dashboard\": dashboard unavailable"; got != want {
		t.Fatalf("check error = %q, want %q", got, want)
	}
	if got, want := performed, []string{"opens dashboard"}; !equalDescriptions(got, want) {
		t.Fatalf("performed activities = %v, want %v", got, want)
	}
}

func equalDescriptions(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
