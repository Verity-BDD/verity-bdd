package examples

import (
	"context"
	"fmt"
	"io"

	verity "github.com/verity-bdd/verity-bdd"
	"github.com/verity-bdd/verity-bdd/verity_reporting/console_reporter"
)

type printActivity string

func (a printActivity) Description() string           { return string(a) }
func (printActivity) FailureMode() verity.FailureMode { return verity.FailFast }
func (a printActivity) PerformAs(context.Context, verity.Actor) error {
	fmt.Println(a)
	return nil
}

func ExampleCheckWhether() {
	reporter := console_reporter.NewConsoleReporter()
	reporter.SetOutput(io.Discard)

	testCtx := &exampleTestContext{name: "ExampleCheckWhether"}
	test := verity.NewVerityTest(testCtx, verity.Scene{Reporter: reporter})
	defer testCtx.RunCleanups()

	actor := test.ActorCalled("Ava")
	actor.AttemptsTo(
		verity.CheckWhether(verity.QuestionAbout("whether Ava is signed in", func(_ context.Context, actor verity.Actor) (bool, error) {
			return actor.Name() == "Ava", nil
		})).
			AndIfSo(printActivity("opens the account page")).
			Otherwise(printActivity("opens the sign-in page")),
	)

	// Output:
	// opens the account page
}
