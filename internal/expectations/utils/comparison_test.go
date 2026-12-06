package utils_test

import (
	"strings"
	"testing"

	"github.com/verity-bdd/verity-bdd/internal/expectations/utils"
)

func TestCompareValuesRejectsNonNumericOperands(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		actual      interface{}
		expected    interface{}
		wantContext string
	}{
		{
			name:        "actual value",
			actual:      "not a number",
			expected:    1,
			wantContext: "cannot compare actual value",
		},
		{
			name:        "expected value",
			actual:      1,
			expected:    "not a number",
			wantContext: "cannot compare expected value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := utils.CompareValues(tt.actual, tt.expected, ">")
			if err == nil {
				t.Fatalf("CompareValues(%v, %v, %q) returned nil error", tt.actual, tt.expected, ">")
			}
			if !strings.Contains(err.Error(), tt.wantContext) {
				t.Errorf("CompareValues(%v, %v, %q) error = %q, want context %q", tt.actual, tt.expected, ">", err, tt.wantContext)
			}
		})
	}
}

func TestCompareValuesRequiresStrictInequality(t *testing.T) {
	t.Parallel()

	for _, operator := range []string{">", "<"} {
		t.Run(operator, func(t *testing.T) {
			t.Parallel()

			if err := utils.CompareValues(1, 1, operator); err == nil {
				t.Errorf("CompareValues(1, 1, %q) returned nil error for equal values", operator)
			}
		})
	}
}
