package examples

import (
	"context"
	"testing"
	"time"

	verity "github.com/verity-bdd/verity-bdd"
	"github.com/verity-bdd/verity-bdd/verity_abilities/take_notes"
	"github.com/verity-bdd/verity-bdd/verity_abilities/wait"
	expectations "github.com/verity-bdd/verity-bdd/verity_expectations"
	"github.com/verity-bdd/verity-bdd/verity_expectations/ensure"
)

func TestWaitUntilAndStopIfFailedExample(t *testing.T) {
	test := verity.NewVerityTestWithContext(context.Background(), t)
	fulfillmentCoordinator := test.ActorCalled("Fulfillment coordinator").WhoCan(take_notes.UsingEmptyNotepad())
	shipmentStatus := verity.QuestionAbout("shipment status", func(context.Context, verity.Actor) (string, error) {
		return "dispatched", nil
	})
	prepareDispatchedShipmentForDelivery := verity.TaskWhere(
		"#actor prepares the dispatched shipment for delivery",
		take_notes.TakeNoteOf(true).As("shipment prepared for delivery"),
	)

	fulfillmentCoordinator.AttemptsTo(
		wait.Until(shipmentStatus, expectations.Equals("dispatched")).
			For(5*time.Second).
			CheckingEvery(250*time.Millisecond).
			AndStopIfFailed(),
		prepareDispatchedShipmentForDelivery,
		ensure.That(take_notes.Note[bool]("shipment prepared for delivery"), expectations.Equals(true)),
	)
}
