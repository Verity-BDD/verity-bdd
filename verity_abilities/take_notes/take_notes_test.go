package take_notes_test

import (
	"testing"

	"github.com/verity-bdd/verity-bdd/verity_abilities/take_notes"
)

func TestNewNoteBookReturnsUsableNotepad(t *testing.T) {
	t.Parallel()
	notepad := take_notes.NewNoteBook()

	notepad.Set("token", "abc")
	value, err := notepad.Get("token")
	if err != nil {
		t.Fatalf("expected public notebook to store notes, got error: %v", err)
	}
	if value != "abc" {
		t.Fatalf("expected abc, got %v", value)
	}
}

func TestUsingReturnsAbilityBackedByProvidedNotepad(t *testing.T) {
	t.Parallel()
	notepad := take_notes.NotepadWith(map[string]any{"token": "abc"})

	ability := take_notes.Using(notepad)
	takeNotesAbility, ok := ability.(*take_notes.TakeNotesAbility)
	if !ok {
		t.Fatalf("expected *TakeNotesAbility, got %T", ability)
	}

	value, err := takeNotesAbility.Get("token")
	if err != nil {
		t.Fatalf("expected provided notepad note, got error: %v", err)
	}
	if value != "abc" {
		t.Fatalf("expected abc, got %v", value)
	}
}

func TestNoteDescribesRequestedNote(t *testing.T) {
	t.Parallel()

	description := take_notes.Note[string]("token").Description()
	if description != `the note "token"` {
		t.Fatalf("expected note description, got %q", description)
	}
}
