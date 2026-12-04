package examples

import (
	"testing"

	verity "github.com/verity-bdd/verity-bdd"
	"github.com/verity-bdd/verity-bdd/verity_abilities/take_notes"
	expectations "github.com/verity-bdd/verity-bdd/verity_expectations"
	"github.com/verity-bdd/verity-bdd/verity_expectations/ensure"
)

type registeredProfile struct {
	name string
}

func registersAProfile() verity.Task {
	return verity.TaskWhere(
		"registers a profile",
		take_notes.TakeNoteOf(&registeredProfile{name: "Riley"}).As("registered profile"),
	)
}

// TestExistExpectation demonstrates asserting that a task registered a profile.
func TestExistExpectation(t *testing.T) {
	test := verity.NewVerityTest(t, verity.Scene{})
	actor := test.ActorCalled("Riley").WhoCan(take_notes.UsingEmptyNotepad())

	actor.AttemptsTo(
		registersAProfile(),
		ensure.That(
			take_notes.Note[*registeredProfile]("registered profile"),
			expectations.Exist[*registeredProfile](),
		),
	)
}
