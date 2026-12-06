package reporting_test

import (
	"io"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/verity-bdd/verity-bdd/internal/reporting"
)

func TestActivityTrackerEmitsActorAwareDescriptionsAtPlaceholderBoundaries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		activity    string
		actorName   string
		description string
	}{
		{
			name:        "actor name is unavailable",
			activity:    "#actor reviews the report",
			description: "#actor reviews the report",
		},
		{
			name:        "activity is exactly the placeholder and trailing space",
			activity:    "#actor ",
			actorName:   "Alice",
			description: "Alice ",
		},
		{
			name:        "activity is shorter than the placeholder and trailing space",
			activity:    "#actor",
			actorName:   "Alice",
			description: "#actor",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reporter := &recordingReporter{}
			tracker := reporting.NewActivityTrackerWithActor(reporter, tt.activity, tt.actorName)

			tracker.Start()
			tracker.Finish(nil)

			require.Equal(t, tt.description, reporter.startedDescription)
			require.Equal(t, tt.description, reporter.finishedDescription)
		})
	}
}

type recordingReporter struct {
	startedDescription  string
	finishedDescription string
}

func (r *recordingReporter) OnStepStart(description string) {
	r.startedDescription = description
}

func (r *recordingReporter) OnStepFinish(result reporting.TestResult) {
	r.finishedDescription = result.Name()
}

func (*recordingReporter) OnLog(reporting.LogEntry) {}

func (*recordingReporter) OnTestStart(string) {}

func (*recordingReporter) OnTestFinish(reporting.TestResult) {}

func (*recordingReporter) SetOutput(io.Writer) {}
