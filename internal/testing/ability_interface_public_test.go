package testing_test

import (
	"testing"

	verity "github.com/verity-bdd/verity-bdd"
)

type searchable interface {
	Search() string
}

type unrelatedAbility struct{}

type concreteAbility struct {
	result string
}

type searchAbility struct {
	result string
}

func (a *searchAbility) Search() string { return a.result }

func TestAbilityOfFindsInterfaceImplementationAfterUnrelatedAbility(t *testing.T) {
	t.Parallel()

	expected := &searchAbility{result: "found"}
	actor := verity.NewVerityTest(t, verity.Scene{}).
		ActorCalled("Searcher").
		WhoCan(&unrelatedAbility{}, expected)

	actual, err := verity.AbilityOf[searchable](actor)
	if err != nil {
		t.Fatalf("expected interface ability lookup to succeed: %v", err)
	}
	if actual != expected {
		t.Fatalf("expected matching ability %p, got %p", expected, actual)
	}
}

func TestActorAbilityToFindsConcreteValueWithPointerToken(t *testing.T) {
	t.Parallel()

	expected := concreteAbility{result: "found"}
	actor := verity.NewVerityTest(t, verity.Scene{}).
		ActorCalled("Searcher").
		WhoCan(expected)

	actual, err := actor.AbilityTo((*concreteAbility)(nil))
	if err != nil {
		t.Fatalf("expected concrete ability lookup to succeed: %v", err)
	}
	if actual != expected {
		t.Fatalf("expected matching ability %#v, got %#v", expected, actual)
	}
}
