package reporting_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/verity-bdd/verity-bdd/internal/reporting"
	"github.com/verity-bdd/verity-bdd/internal/reporting/mocks"
)

func TestActivityTrackerForwardsResultMetadataToReporter(t *testing.T) {
	t.Parallel()

	reporter := mocks.NewMockReporter(gomock.NewController(t))
	attachments := []reporting.Attachment{
		{
			Name:        "response",
			ContentType: "application/json",
			Content:     []byte(`{"ok":true}`),
		},
	}

	reporter.EXPECT().OnStepFinish(gomock.Any()).Do(func(result reporting.TestResult) {
		require.Positive(t, result.Duration())
		require.Equal(t, attachments, result.Attachments())
	})

	tracker := reporting.NewActivityTracker(reporter, "fetches response")
	time.Sleep(time.Millisecond)
	tracker.Finish(nil, attachments...)
}
