package console_reporter

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verity-bdd/verity-bdd/internal/reporting"
)

type stubResult struct {
	name        string
	status      reporting.Status
	duration    float64
	err         error
	attachments []reporting.Attachment
}

func (sr *stubResult) Name() string {
	return sr.name
}

func (sr *stubResult) Status() reporting.Status {
	return sr.status
}

func (sr *stubResult) Duration() float64 {
	return sr.duration
}

func (sr *stubResult) Error() error {
	return sr.err
}

func (sr *stubResult) Attachments() []reporting.Attachment {
	return sr.attachments
}

func TestConsoleReporterRendersLogAtCurrentNestingLevel(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	reporter := NewConsoleReporter()
	reporter.SetOutput(&buf)

	reporter.OnStepStart("Sam creates checkout")
	reporter.OnStepStart("Sam logs")
	reporter.OnLog(reporting.LogEntry{ActorName: "Sam", Values: []string{"Current page", "Checkout"}})

	require.Equal(t, "    ℹ️ Sam: Current page Checkout\n", buf.String())
}

func TestConsoleReporterPrintsAttachmentsOnFailure(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	reporter := NewConsoleReporter()
	reporter.SetOutput(&buf)

	result := &stubResult{
		name:     "NotesFailed",
		status:   reporting.StatusFailed,
		duration: 0.05,
		err:      errors.New("boom"),
		attachments: []reporting.Attachment{
			{
				Name:        "notes",
				ContentType: "application/json",
				Content:     []byte(`{"token":"secret"}`),
			},
		},
	}

	reporter.OnTestFinish(result)

	require.Equal(t, "❌ NotesFailed: FAILED (0.05s)\n"+
		"   Error: boom\n"+
		"   Attachments:\n"+
		"   - notes (application/json): {\"token\":\"secret\"}\n\n", buf.String())
}

func TestConsoleReporterRendersStepLifecycleAndResetsIndentationForANewTest(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	reporter := NewConsoleReporter()
	reporter.SetOutput(&buf)

	reporter.OnStepStart("abandoned setup")
	reporter.OnTestStart("Checkout")
	reporter.OnStepStart("Sam creates checkout")
	reporter.OnStepStart("Sam pays")
	reporter.OnStepFinish(&stubResult{
		name:     "Sam pays",
		status:   reporting.StatusFailed,
		duration: 0.25,
		err:      errors.New("card declined"),
	})
	reporter.OnStepFinish(&stubResult{
		name:     "Sam creates checkout",
		status:   reporting.StatusPassed,
		duration: 0.5,
	})
	reporter.OnLog(reporting.LogEntry{ActorName: "Sam", Values: []string{"checkout complete"}})

	require.Equal(t, "🚀 Starting: Checkout\n"+
		"    ❌ Sam pays (0.25s)\n"+
		"       Error: card declined\n"+
		"  ✅ Sam creates checkout (0.50s)\n"+
		"ℹ️ Sam: checkout complete\n", buf.String())
}

func TestConsoleReporterRendersTestStatusesWithBlankLineSeparation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		result   *stubResult
		expected string
	}{
		{
			name: "passed",
			result: &stubResult{
				name:     "Checkout",
				status:   reporting.StatusPassed,
				duration: 1.25,
			},
			expected: "✅ Checkout: PASSED (1.25s)\n\n",
		},
		{
			name: "failed",
			result: &stubResult{
				name:     "Checkout",
				status:   reporting.StatusFailed,
				duration: 1.25,
				err:      errors.New("card declined"),
			},
			expected: "❌ Checkout: FAILED (1.25s)\n   Error: card declined\n\n",
		},
		{
			name: "skipped",
			result: &stubResult{
				name:     "Checkout",
				status:   reporting.StatusSkipped,
				duration: 1.25,
			},
			expected: "⏭️ Checkout: SKIPPED (1.25s)\n\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			reporter := NewConsoleReporter()
			reporter.SetOutput(&buf)

			reporter.OnTestFinish(tt.result)

			require.Equal(t, tt.expected, buf.String())
		})
	}
}
