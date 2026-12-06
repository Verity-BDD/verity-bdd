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

	output := buf.String()
	require.Contains(t, output, "FAILED")
	require.Contains(t, output, "Error: boom")
	require.Contains(t, output, "Attachments:")
	require.Contains(t, output, "- notes (application/json): {\"token\":\"secret\"}")
}

func TestConsoleReporterFormatsStepDescriptions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		description string
		expected    string
	}{
		{name: "empty description", description: "", expected: ""},
		{name: "actor marker only", description: "#actor ", expected: ""},
		{name: "actor prefix", description: "#actor creates checkout", expected: "Creates checkout"},
		{name: "actor text without separator", description: "#actor", expected: "#actor"},
		{name: "text shorter than actor prefix", description: "#acto ", expected: "#acto "},
		{name: "ASCII lower bound", description: "acts", expected: "Acts"},
		{name: "ASCII upper bound", description: "zips", expected: "Zips"},
		{name: "single ASCII lowercase", description: "a", expected: "A"},
		{name: "lowercase before uppercase", description: "aA", expected: "AA"},
		{name: "lowercase before punctuation", description: "a{", expected: "A{"},
		{name: "before ASCII lowercase", description: "`acts", expected: "`acts"},
		{name: "after ASCII lowercase", description: "{acts", expected: "{acts"},
		{name: "already capitalized", description: "Acts", expected: "Acts"},
		{name: "non-ASCII lowercase", description: "éclair", expected: "éclair"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			reporter := NewConsoleReporter()
			reporter.SetOutput(&buf)

			reporter.OnStepFinish(&stubResult{name: tt.description})

			require.Equal(t, "✅ "+tt.expected+" (0.00s)\n", buf.String())
		})
	}
}
