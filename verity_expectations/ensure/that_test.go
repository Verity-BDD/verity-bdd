package ensure_test

import (
	"testing"
	"time"

	answerable "github.com/verity-bdd/verity-bdd/verity_answerable"
	ve "github.com/verity-bdd/verity-bdd/verity_expectations"
	"github.com/verity-bdd/verity-bdd/verity_expectations/ensure"
)

func TestThatAfterCompiles(t *testing.T) {
	t.Parallel()

	_ = ensure.That(answerable.ValueOf("ready"), ve.Equals("ready")).After(time.Second)
}
