package expectations_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	coreMocks "github.com/verity-bdd/verity-bdd/internal/core/testing/mocks"
	"github.com/verity-bdd/verity-bdd/internal/expectations"
)

func TestContainsSubstringAnswerTo_PassesWhenQuestionAnswerMatches(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockQ := coreMocks.NewMockQuestion[string](ctrl)
	mockQ.EXPECT().AnsweredBy(gomock.Any(), gomock.Any()).Return("world", nil)
	mockQ.EXPECT().Description().Return("the substring").AnyTimes()

	err := expectations.ContainsSubstringAnswerTo(mockQ).Evaluate(context.Background(), nil, "hello world")
	assert.NoError(t, err)
}

func TestContainsSubstringAnswerTo_FailsWhenQuestionErrors(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockQ := coreMocks.NewMockQuestion[string](ctrl)
	mockQ.EXPECT().AnsweredBy(gomock.Any(), gomock.Any()).Return("", errors.New("q failed"))
	mockQ.EXPECT().Description().Return("the substring").AnyTimes()

	err := expectations.ContainsSubstringAnswerTo(mockQ).Evaluate(context.Background(), nil, "hello world")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "q failed")
}

func TestContainsKeyAnswerTo_PassesWhenQuestionAnswerMatches(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockQ := coreMocks.NewMockQuestion[string](ctrl)
	mockQ.EXPECT().AnsweredBy(gomock.Any(), gomock.Any()).Return("name", nil)
	mockQ.EXPECT().Description().Return("the key").AnyTimes()

	err := expectations.ContainsKeyAnswerTo(mockQ).Evaluate(context.Background(), nil, map[string]interface{}{"name": "Alice"})
	assert.NoError(t, err)
}

func TestContainsKeyAnswerTo_FailsWhenQuestionErrors(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockQ := coreMocks.NewMockQuestion[string](ctrl)
	mockQ.EXPECT().AnsweredBy(gomock.Any(), gomock.Any()).Return("", errors.New("q failed"))
	mockQ.EXPECT().Description().Return("the key").AnyTimes()

	err := expectations.ContainsKeyAnswerTo(mockQ).Evaluate(context.Background(), nil, map[string]interface{}{"name": "Alice"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "q failed")
}

func TestContainsSubstringAnswerTo_FailsWhenSubstringNotFound(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockQ := coreMocks.NewMockQuestion[string](ctrl)
	mockQ.EXPECT().AnsweredBy(gomock.Any(), gomock.Any()).Return("missing", nil)
	mockQ.EXPECT().Description().Return("the substring").AnyTimes()

	err := expectations.ContainsSubstringAnswerTo(mockQ).Evaluate(context.Background(), nil, "hello world")
	require.Error(t, err)
}

func TestContainsKeyAnswerTo_FailsWhenKeyNotFound(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockQ := coreMocks.NewMockQuestion[string](ctrl)
	mockQ.EXPECT().AnsweredBy(gomock.Any(), gomock.Any()).Return("age", nil)
	mockQ.EXPECT().Description().Return("the key").AnyTimes()

	err := expectations.ContainsKeyAnswerTo(mockQ).Evaluate(context.Background(), nil, map[string]interface{}{"name": "Alice"})
	require.Error(t, err)
}

func TestContainsSubstring_DescribesExpectedSubstring(t *testing.T) {
	t.Parallel()

	description := expectations.ContainsSubstring("world").Description()

	assert.Equal(t, "contains 'world'", description)
}

func TestContainsSubstring_EvaluatesActualValue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		actual      string
		expectedErr string
	}{
		{name: "empty", actual: "", expectedErr: "expected string to contain 'world', but got empty string"},
		{name: "present", actual: "hello world"},
		{name: "absent", actual: "hello there", expectedErr: "expected string to contain 'world', but got 'hello there'"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := expectations.ContainsSubstring("world").Evaluate(context.Background(), nil, tt.actual)

			if tt.expectedErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.expectedErr)
		})
	}
}

func TestContainsKey_EvaluatesActualValue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		actual      interface{}
		expectedErr string
	}{
		{name: "empty", actual: map[string]interface{}{}, expectedErr: "expected map to contain key 'name'"},
		{name: "wrong shape", actual: "Alice", expectedErr: "expected a map, but got string"},
		{name: "present", actual: map[string]interface{}{"name": "Alice"}},
		{name: "absent", actual: map[string]interface{}{"age": 42}, expectedErr: "expected map to contain key 'name'"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := expectations.ContainsKey("name").Evaluate(context.Background(), nil, tt.actual)

			if tt.expectedErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.expectedErr)
		})
	}
}
