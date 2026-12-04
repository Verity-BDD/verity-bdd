package examples

import (
	"context"
	"testing"
	"time"

	verity "github.com/verity-bdd/verity-bdd"
	"github.com/verity-bdd/verity-bdd/verity_abilities/wait"
	expectations "github.com/verity-bdd/verity-bdd/verity_expectations"
	"github.com/verity-bdd/verity-bdd/verity_expectations/ensure"
)

func TestWaitUntilAndStopIfFailedExample(t *testing.T) {
	test := verity.NewVerityTestWithContext(context.Background(), t)
	shopper := test.ActorCalled("Shopper")
	shipmentStatus := verity.QuestionAbout("shipment status", func(context.Context, verity.Actor) (string, error) {
		return "dispatched", nil
	})

	shopper.AttemptsTo(
		wait.Until(shipmentStatus, expectations.Equals("dispatched")).
			For(5*time.Second).
			CheckingEvery(250*time.Millisecond).
			AndStopIfFailed(),
		ensure.That(shipmentStatus, expectations.Equals("dispatched")),
	)
}
