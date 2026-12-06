package testing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/verity-bdd/verity-bdd/internal/abilities"
	"github.com/verity-bdd/verity-bdd/internal/core"
	"github.com/verity-bdd/verity-bdd/internal/reporting"
	"github.com/verity-bdd/verity-bdd/internal/reporting/console_reporter"
	reportingMocks "github.com/verity-bdd/verity-bdd/internal/reporting/mocks"
	"github.com/verity-bdd/verity-bdd/internal/testing/mocks"

	"github.com/verity-bdd/verity-bdd/internal/abilities/take_notes"
)

type sceneDefaultAbility struct {
	owner string
}

type unrelatedCollectionAbility struct {
	values map[string]any
}

func (a *unrelatedCollectionAbility) All() map[string]any {
	return a.values
}

type countingReporter struct {
	finishCount atomic.Int64
}

func (*countingReporter) OnTestStart(string) {}

func (r *countingReporter) OnTestFinish(reporting.TestResult) {
	r.finishCount.Add(1)
}

func (*countingReporter) OnStepStart(string) {}

func (*countingReporter) OnStepFinish(reporting.TestResult) {}
func (*countingReporter) OnLog(reporting.LogEntry)          {}

func (*countingReporter) SetOutput(io.Writer) {}

func TestNewVerityTest_ConfiguredByScene(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockReporter := reportingMocks.NewMockReporter(ctrl)
	mockTestContext := mocks.NewMockTestContext(ctrl)

	sceneCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	scene := Scene{
		Context:  sceneCtx,
		Reporter: mockReporter,
		DefaultAbilities: []DefaultAbilityFactory{
			func(actorName string) abilities.Ability {
				return &sceneDefaultAbility{owner: actorName}
			},
		},
	}

	mockTestContext.EXPECT().Helper()
	mockTestContext.EXPECT().Name().Return("SceneConfiguredTest")
	mockTestContext.EXPECT().Cleanup(gomock.Any())
	mockTestContext.EXPECT().Failed().Return(false)

	mockReporter.EXPECT().OnTestStart("SceneConfiguredTest")
	mockReporter.EXPECT().OnTestFinish(gomock.Any())

	test := NewVerityTest(mockTestContext, scene)
	actor := test.ActorCalled("Sam")

	require.Same(t, sceneCtx, actor.Context())

	ability, err := actor.AbilityTo(&sceneDefaultAbility{})
	require.NoError(t, err)
	require.Equal(t, "Sam", ability.(*sceneDefaultAbility).owner)

	test.Shutdown()
}

func TestSceneMetadataIsCopiedIntoTestResult(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockReporter := reportingMocks.NewMockReporter(ctrl)
	mockTestContext := mocks.NewMockTestContext(ctrl)
	links := []reporting.Link{{Name: "Requirement 42", URL: "https://requirements.example/42", Type: "requirement"}}

	mockTestContext.EXPECT().Helper()
	mockTestContext.EXPECT().Name().Return("MetadataTest")
	mockTestContext.EXPECT().Cleanup(gomock.Any())
	mockTestContext.EXPECT().Failed().Return(false)
	mockReporter.EXPECT().OnTestStart("MetadataTest")
	mockReporter.EXPECT().OnTestFinish(gomock.Any()).Do(func(result reporting.TestResult) {
		provider, ok := result.(reporting.TestMetadataProvider)
		require.True(t, ok)
		metadata := provider.Metadata()
		require.Equal(t, "Verifies the requirement", metadata.Description)
		require.Equal(t, []reporting.Link{{Name: "Requirement 42", URL: "https://requirements.example/42", Type: "requirement"}}, metadata.Links)

		metadata.Links[0].Name = "mutated result"
		require.Equal(t, "Requirement 42", provider.Metadata().Links[0].Name)
	})

	test := NewVerityTest(mockTestContext, Scene{
		Reporter: mockReporter,
		ReportMeta: reporting.TestMetadata{
			Description: "Verifies the requirement",
			Links:       links,
		},
	})
	links[0].Name = "mutated scene"

	test.Shutdown()
}

func TestSceneDefaultAbilities_AreIsolatedPerActor(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	test := NewVerityTest(t, Scene{
		Context: ctx,
		DefaultAbilities: []DefaultAbilityFactory{
			func(actorName string) abilities.Ability {
				return take_notes.UsingEmptyNotepad()
			},
		},
	})

	alice := test.ActorCalled("Alice")
	bob := test.ActorCalled("Bob")

	aliceAbilityRaw, err := alice.AbilityTo(&take_notes.TakeNotesAbility{})
	require.NoError(t, err)
	bobAbilityRaw, err := bob.AbilityTo(&take_notes.TakeNotesAbility{})
	require.NoError(t, err)

	aliceNotes := aliceAbilityRaw.(*take_notes.TakeNotesAbility)
	bobNotes := bobAbilityRaw.(*take_notes.TakeNotesAbility)

	aliceNotes.Set("token", "alice-secret")

	aliceToken, err := aliceNotes.Get("token")
	require.NoError(t, err)
	require.Equal(t, "alice-secret", aliceToken)

	bobToken, err := bobNotes.Get("token")
	require.Error(t, err)
	require.Nil(t, bobToken)

	require.NotSame(t, aliceNotes, bobNotes)
}

func TestSceneDefaultAbilities_CanPreFillNotesByActorName(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{
		Context: context.Background(),
		DefaultAbilities: []DefaultAbilityFactory{
			func(actorName string) abilities.Ability {
				return take_notes.Using(take_notes.NotepadWith(map[string]any{
					"firstName": actorName,
					"role":      "Tester",
				}))
			},
		},
	})

	alice := test.ActorCalled("Alice")
	bob := test.ActorCalled("Bob")

	aliceAbilityRaw, err := alice.AbilityTo(&take_notes.TakeNotesAbility{})
	require.NoError(t, err)
	bobAbilityRaw, err := bob.AbilityTo(&take_notes.TakeNotesAbility{})
	require.NoError(t, err)

	aliceNotes := aliceAbilityRaw.(*take_notes.TakeNotesAbility)
	bobNotes := bobAbilityRaw.(*take_notes.TakeNotesAbility)

	aliceFirstName, err := aliceNotes.Get("firstName")
	require.NoError(t, err)
	bobFirstName, err := bobNotes.Get("firstName")
	require.NoError(t, err)

	require.Equal(t, "Alice", aliceFirstName)
	require.Equal(t, "Bob", bobFirstName)

	role, err := aliceNotes.Get("role")
	require.NoError(t, err)
	require.Equal(t, "Tester", role)
}

func TestVerityTestWithConsoleReporter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	// Create a VerityTest with console reporter
	test := NewVerityTestWithReporter(ctx, t, console_reporter.NewConsoleReporter())

	actor := test.ActorCalled("TestActor")
	require.NotNil(t, actor)

	// Verify that reporter is configured
	adapter := test.GetReporterAdapter()
	require.NotNil(t, adapter)
	require.IsType(t, &console_reporter.ConsoleReporter{}, adapter.GetReporter())
}

func TestNewVerityTestUsesConsoleReporter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	test := NewVerityTestWithContext(ctx, t)

	adapter := test.GetReporterAdapter()
	require.NotNil(t, adapter)

	// Verify it's a ConsoleReporter
	reporter := adapter.GetReporter()
	_, isConsole := reporter.(*console_reporter.ConsoleReporter)
	require.True(t, isConsole, "Expected ConsoleReporter")
}

func TestVerityTestLifecycleReporting(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockReporter := reportingMocks.NewMockReporter(ctrl)
	mockTestContext := mocks.NewMockTestContext(ctrl)

	// Expect test lifecycle events
	mockReporter.EXPECT().OnTestStart("TestExample")
	mockReporter.EXPECT().OnTestFinish(gomock.Any()).Do(func(result reporting.TestResult) {
		require.Equal(t, "TestExample", result.Name())
		require.Equal(t, reporting.StatusPassed, result.Status())
		require.True(t, result.Duration() >= 0)
		require.NoError(t, result.Error())
	})

	mockTestContext.EXPECT().Name().Return("TestExample")
	mockTestContext.EXPECT().Failed().Return(false)
	mockTestContext.EXPECT().Helper()
	mockTestContext.EXPECT().Cleanup(gomock.Any())

	ctx := context.Background()
	test := NewVerityTestWithReporter(ctx, mockTestContext, mockReporter)

	// Simulate test end
	test.Shutdown()
}

func TestVerityTestLifecycleReportingFailed(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockReporter := reportingMocks.NewMockReporter(ctrl)
	mockTestContext := mocks.NewMockTestContext(ctrl)

	// Expect test lifecycle events for failed test
	mockReporter.EXPECT().OnTestStart("FailedTest")
	mockReporter.EXPECT().OnTestFinish(gomock.Any()).Do(func(result reporting.TestResult) {
		require.Equal(t, "FailedTest", result.Name())
		require.Equal(t, reporting.StatusFailed, result.Status())
		require.True(t, result.Duration() >= 0)
		require.Error(t, result.Error())
		require.Equal(t, "test failed", result.Error().Error())
	})

	mockTestContext.EXPECT().Name().Return("FailedTest")
	mockTestContext.EXPECT().Failed().Return(true)
	mockTestContext.EXPECT().Helper()
	mockTestContext.EXPECT().Cleanup(gomock.Any())

	ctx := context.Background()
	test := NewVerityTestWithReporter(ctx, mockTestContext, mockReporter)

	// Simulate test end
	test.Shutdown()
}

func TestVerityTestAddsNotesAttachmentOnShutdown(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockReporter := reportingMocks.NewMockReporter(ctrl)
	mockTestContext := mocks.NewMockTestContext(ctrl)

	mockReporter.EXPECT().OnTestStart("NotesTest")
	mockReporter.EXPECT().OnTestFinish(gomock.Any()).Do(func(result reporting.TestResult) {
		attachments := result.Attachments()
		require.Len(t, attachments, 1)

		attachment := attachments[0]
		require.Equal(t, "notes", attachment.Name)
		require.Equal(t, "application/json", attachment.ContentType)

		var payload map[string]map[string]any
		require.NoError(t, json.Unmarshal(attachment.Content, &payload))

		notesForActor, ok := payload["Sam"]
		require.True(t, ok, "expected notes for actor Sam")
		require.Equal(t, "secret", notesForActor["token"])
		intCount, ok := notesForActor["count"].(float64)
		require.True(t, ok, "expected numeric count")
		require.Equal(t, float64(2), intCount)
	})

	mockTestContext.EXPECT().Name().Return("NotesTest")
	mockTestContext.EXPECT().Failed().Return(false)
	mockTestContext.EXPECT().Helper()
	mockTestContext.EXPECT().Cleanup(gomock.Any())

	ctx := context.Background()
	test := NewVerityTestWithReporter(ctx, mockTestContext, mockReporter)

	actor := test.ActorCalled("Sam").WhoCan(take_notes.UsingEmptyNotepad())
	ability, err := actor.AbilityTo(&take_notes.TakeNotesAbility{})
	require.NoError(t, err)
	notebook := ability.(*take_notes.TakeNotesAbility)
	notebook.Set("token", "secret")
	notebook.Set("count", 2)

	test.Shutdown()
}

func TestVerityTestAddsNotesAttachmentOnFailure(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockReporter := reportingMocks.NewMockReporter(ctrl)
	mockTestContext := mocks.NewMockTestContext(ctrl)

	mockReporter.EXPECT().OnTestStart("NotesFailedTest")
	mockReporter.EXPECT().OnTestFinish(gomock.Any()).Do(func(result reporting.TestResult) {
		require.Equal(t, "NotesFailedTest", result.Name())
		require.Equal(t, reporting.StatusFailed, result.Status())
		require.Error(t, result.Error())
		require.EqualError(t, result.Error(), "test failed")

		attachments := result.Attachments()
		require.Len(t, attachments, 1)

		attachment := attachments[0]
		require.Equal(t, "notes", attachment.Name)
		require.Equal(t, "application/json", attachment.ContentType)

		var payload map[string]map[string]any
		require.NoError(t, json.Unmarshal(attachment.Content, &payload))

		notesForActor, ok := payload["Sam"]
		require.True(t, ok, "expected notes for actor Sam")
		require.Equal(t, "secret", notesForActor["token"])
		intCount, ok := notesForActor["count"].(float64)
		require.True(t, ok, "expected numeric count")
		require.Equal(t, float64(3), intCount)
	})

	mockTestContext.EXPECT().Name().Return("NotesFailedTest")
	mockTestContext.EXPECT().Failed().Return(true)
	mockTestContext.EXPECT().Helper()
	mockTestContext.EXPECT().Cleanup(gomock.Any())

	ctx := context.Background()
	test := NewVerityTestWithReporter(ctx, mockTestContext, mockReporter)

	actor := test.ActorCalled("Sam").WhoCan(take_notes.UsingEmptyNotepad())
	ability, err := actor.AbilityTo(&take_notes.TakeNotesAbility{})
	require.NoError(t, err)
	notebook := ability.(*take_notes.TakeNotesAbility)
	notebook.Set("token", "secret")
	notebook.Set("count", 3)

	test.Shutdown()
}

func TestVerityTestOmitsNotesAttachmentWhenNotebooksAreEmpty(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockReporter := reportingMocks.NewMockReporter(ctrl)

	mockReporter.EXPECT().OnTestStart(t.Name())
	mockReporter.EXPECT().OnTestFinish(gomock.Any()).Do(func(result reporting.TestResult) {
		require.Empty(t, result.Attachments())
	})

	test := NewVerityTestWithReporter(context.Background(), t, mockReporter)
	test.ActorCalled("Empty").WhoCan(take_notes.UsingEmptyNotepad())

	test.Shutdown()
}

func TestVerityTestCollectsNotesAcrossUnrelatedAbilitiesAndActors(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	mockReporter := reportingMocks.NewMockReporter(ctrl)

	mockReporter.EXPECT().OnTestStart(t.Name())
	mockReporter.EXPECT().OnTestFinish(gomock.Any()).Do(func(result reporting.TestResult) {
		attachments := result.Attachments()
		require.Len(t, attachments, 1)

		var payload map[string]map[string]any
		require.NoError(t, json.Unmarshal(attachments[0].Content, &payload))
		require.Equal(t, map[string]map[string]any{
			"Alex": {"region": "west"},
			"Sam":  {"token": "secret"},
		}, payload)
	})

	test := NewVerityTestWithReporter(context.Background(), t, mockReporter)
	test.ActorCalled("Sam").WhoCan(
		&unrelatedCollectionAbility{values: map[string]any{"leak": "not a note"}},
		take_notes.Using(take_notes.NotepadWith(map[string]any{"token": "secret"})),
	)
	test.ActorCalled("Alex").WhoCan(
		take_notes.Using(take_notes.NotepadWith(map[string]any{"region": "west"})),
	)
	test.ActorCalled("Empty").WhoCan(take_notes.UsingEmptyNotepad())

	test.Shutdown()
}

func TestNewVerityNames(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	test := NewVerityTest(t, Scene{})
	require.NotNil(t, test)

	withContext := NewVerityTestWithContext(ctx, t)
	require.NotNil(t, withContext)

	withReporter := NewVerityTestWithReporter(ctx, t, console_reporter.NewConsoleReporter())
	require.NotNil(t, withReporter)
}

func TestVerityTestActors_EmptySnapshotIsNonNil(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{})

	actors := test.Actors()

	require.NotNil(t, actors)
	require.Empty(t, actors)
}

func TestVerityTestActors_IncludesEveryRegisteredActorInstance(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{})
	emptyName := test.ActorCalled("")
	alice := test.ActorCalled("Alice")

	actors := test.Actors()

	require.Len(t, actors, 2)
	require.Contains(t, actors, emptyName)
	require.Contains(t, actors, alice)
	require.Same(t, emptyName, actors[0])
	require.Same(t, alice, actors[1])
}

func TestVerityTestActors_SortsUniqueActorsByCaseSensitiveName(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{})
	bob := test.ActorCalled("bob")
	aliceUpper := test.ActorCalled("Alice")
	aliceLower := test.ActorCalled("alice")
	require.Same(t, aliceUpper, test.ActorCalled("Alice"))

	actors := test.Actors()

	require.Len(t, actors, 3)
	require.Equal(t, []string{"Alice", "alice", "bob"}, []string{actors[0].Name(), actors[1].Name(), actors[2].Name()})
	require.Same(t, aliceUpper, actors[0])
	require.Same(t, aliceLower, actors[1])
	require.Same(t, bob, actors[2])
}

func TestVerityTestActors_ReturnsFreshSliceSnapshots(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{})
	alice := test.ActorCalled("Alice")
	bob := test.ActorCalled("Bob")

	first := test.Actors()
	first[0] = bob
	mutated := append(first, alice)

	require.Len(t, mutated, 3)
	require.Equal(t, []core.Actor{alice, bob}, test.Actors())
}

func TestVerityTestActors_ShutdownReleasesRegistryAndReturnsNonNilEmptySnapshot(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{})
	test.ActorCalled("Alice")
	test.Shutdown()

	actors := test.Actors()

	require.Nil(t, test.(*verityTest).actors)
	require.NotNil(t, actors)
	require.Empty(t, actors)
}

func TestVerityTestActorCalled_CompletedBeforeShutdownRemainsLegal(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{})

	alice := test.ActorCalled("Alice")
	test.Shutdown()

	require.Equal(t, "Alice", alice.Name())
	require.Empty(t, test.Actors())
}

func TestVerityTestActorCalled_PanicsAfterShutdown(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{})
	test.Shutdown()

	require.PanicsWithValue(t, "verity: ActorCalled called after Shutdown", func() {
		test.ActorCalled("Alice")
	})
}

func TestActorHasPanicsAfterShutdownWithoutRunningSetup(t *testing.T) {
	t.Parallel()

	test := NewVerityTest(t, Scene{Reporter: &countingReporter{}})
	actor := test.ActorCalled("Sam")
	setupCalls := 0
	test.Shutdown()

	require.PanicsWithValue(t, "verity: Actor.Has called after Shutdown", func() {
		actor.Has(core.FactAbout("late fact", func(context.Context, core.Actor) error {
			setupCalls++
			return nil
		}))
	})
	require.Zero(t, setupCalls)
	require.Nil(t, actor.(*testActor).facts)
}

func TestConcurrentActorHasRegistrationsTearDownExactlyOnce(t *testing.T) {
	t.Parallel()

	const registrations = 64
	test := NewVerityTest(t, Scene{Reporter: &countingReporter{}})
	actor := test.ActorCalled("Sam")
	var setupCalls atomic.Int64
	var teardownCalls atomic.Int64
	start := make(chan struct{})
	var ready sync.WaitGroup
	var calls sync.WaitGroup
	ready.Add(registrations)
	calls.Add(registrations)

	for range registrations {
		go func() {
			defer calls.Done()
			ready.Done()
			<-start
			actor.Has(&callbackFact{
				description: "concurrent fact",
				setup: func(context.Context, core.Actor) error {
					setupCalls.Add(1)
					return nil
				},
				teardown: func(context.Context, core.Actor) error {
					teardownCalls.Add(1)
					return nil
				},
			})
		}()
	}

	ready.Wait()
	close(start)
	calls.Wait()
	test.Shutdown()

	require.Equal(t, int64(registrations), setupCalls.Load())
	require.Equal(t, int64(registrations), teardownCalls.Load())
}

func TestActorHasConcurrentWithShutdownDoesNotLeakFact(t *testing.T) {
	t.Parallel()

	const attempts = 256
	for range attempts {
		test := NewVerityTest(t, Scene{Reporter: &countingReporter{}})
		actor := test.ActorCalled("Sam")
		var setupCalls atomic.Int64
		var teardownCalls atomic.Int64
		start := make(chan struct{})
		var ready sync.WaitGroup
		ready.Add(2)
		hasPanic := make(chan any, 1)
		shutdownDone := make(chan struct{})

		go func() {
			defer func() { hasPanic <- recover() }()
			ready.Done()
			<-start
			actor.Has(&callbackFact{
				description: "racing fact",
				setup: func(context.Context, core.Actor) error {
					setupCalls.Add(1)
					return nil
				},
				teardown: func(context.Context, core.Actor) error {
					teardownCalls.Add(1)
					return nil
				},
			})
		}()
		go func() {
			ready.Done()
			<-start
			test.Shutdown()
			close(shutdownDone)
		}()

		ready.Wait()
		close(start)
		panicValue := <-hasPanic
		<-shutdownDone

		if panicValue == nil {
			require.Equal(t, int64(1), setupCalls.Load())
			require.Equal(t, int64(1), teardownCalls.Load())
		} else {
			require.Equal(t, "verity: Actor.Has called after Shutdown", panicValue)
			require.Zero(t, setupCalls.Load())
			require.Zero(t, teardownCalls.Load())
		}
		require.Nil(t, actor.(*testActor).facts)
	}
}

func TestActorHasSetupCallingActorsConcurrentWithShutdownCompletes(t *testing.T) {
	t.Parallel()

	reporter := &countingReporter{}
	test := NewVerityTest(t, Scene{Reporter: reporter})
	concrete := test.(*verityTest)
	actor := test.ActorCalled("Sam")
	setupEntered := make(chan struct{})
	callActors := make(chan struct{})
	hasDone := make(chan any, 1)
	shutdownDone := make(chan struct{})
	var setupCalls atomic.Int64
	var teardownCalls atomic.Int64

	fact := &callbackFact{
		description: "coordinated fact",
		setup: func(context.Context, core.Actor) error {
			setupCalls.Add(1)
			close(setupEntered)
			<-callActors
			test.Actors()
			return nil
		},
		teardown: func(context.Context, core.Actor) error {
			teardownCalls.Add(1)
			return nil
		},
	}

	go func() {
		defer func() { hasDone <- recover() }()
		actor.Has(fact)
	}()
	<-setupEntered

	go func() {
		test.Shutdown()
		close(shutdownDone)
	}()

	for concrete.mutex.TryLock() {
		shutdownStarted := concrete.shutdown
		concrete.mutex.Unlock()
		if shutdownStarted {
			break
		}
		runtime.Gosched()
	}
	close(callActors)

	require.Nil(t, <-hasDone)
	<-shutdownDone
	require.Equal(t, int64(1), setupCalls.Load())
	require.Equal(t, int64(1), teardownCalls.Load())
	require.Nil(t, actor.(*testActor).facts)
	require.Empty(t, test.Actors())
	require.Equal(t, int64(1), reporter.finishCount.Load())
}

func TestVerityTestActorCalled_ConcurrentWithShutdownLinearizesAtTerminalState(t *testing.T) {
	t.Parallel()
	const attempts = 256

	type actorCallResult struct {
		actor      core.Actor
		panicValue any
	}

	for range attempts {
		reporter := &countingReporter{}
		test := NewVerityTest(t, Scene{Reporter: reporter})
		concrete := test.(*verityTest)

		var ready sync.WaitGroup
		ready.Add(2)
		start := make(chan struct{})
		actorResult := make(chan actorCallResult, 1)
		shutdownPanic := make(chan any, 1)

		go func() {
			result := actorCallResult{}
			defer func() {
				result.panicValue = recover()
				actorResult <- result
			}()
			ready.Done()
			<-start
			result.actor = test.ActorCalled("Alice")
		}()

		go func() {
			var panicValue any
			defer func() {
				panicValue = recover()
				shutdownPanic <- panicValue
			}()
			ready.Done()
			<-start
			test.Shutdown()
		}()

		ready.Wait()
		close(start)
		result := <-actorResult
		require.Nil(t, <-shutdownPanic)

		if result.panicValue == nil {
			require.NotNil(t, result.actor)
			require.Equal(t, "Alice", result.actor.Name())
		} else {
			require.Equal(t, "verity: ActorCalled called after Shutdown", result.panicValue)
			require.Nil(t, result.actor)
		}

		require.Nil(t, concrete.actors, "shutdown must not leave a hidden actor registry")
		require.Empty(t, test.Actors())
		require.PanicsWithValue(t, "verity: ActorCalled called after Shutdown", func() {
			test.ActorCalled("Bob")
		})
		require.Equal(t, int64(1), reporter.finishCount.Load())
	}
}

func TestVerityTestShutdown_RepeatedAndConcurrentCallsReportExactlyOnce(t *testing.T) {
	t.Parallel()
	const callers = 64

	reporter := &countingReporter{}
	test := NewVerityTest(t, Scene{Reporter: reporter})
	test.ActorCalled("Alice")

	var ready sync.WaitGroup
	ready.Add(callers)
	start := make(chan struct{})
	panics := make(chan any, callers)
	var callersWG sync.WaitGroup
	callersWG.Add(callers)
	for range callers {
		go func() {
			defer callersWG.Done()
			var panicValue any
			defer func() {
				panicValue = recover()
				panics <- panicValue
			}()
			ready.Done()
			<-start
			test.Shutdown()
		}()
	}

	ready.Wait()
	close(start)
	callersWG.Wait()
	close(panics)
	for panicValue := range panics {
		require.Nil(t, panicValue)
	}

	test.Shutdown()
	require.Equal(t, int64(1), reporter.finishCount.Load())
	require.Nil(t, test.(*verityTest).actors)
	require.Empty(t, test.Actors())
	require.PanicsWithValue(t, "verity: ActorCalled called after Shutdown", func() {
		test.ActorCalled("Bob")
	})
}

func TestVerityTestActors_ConcurrentSnapshotsAreConsistent(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{})
	const actorCount = 64
	const registrationsPerActor = 4
	const readers = 8
	const snapshotsPerReader = 256

	var ready sync.WaitGroup
	ready.Add(readers + actorCount*registrationsPerActor)
	start := make(chan struct{})
	errs := make(chan error, readers)

	var readerWG sync.WaitGroup
	for range readers {
		readerWG.Add(1)
		go func() {
			defer readerWG.Done()
			ready.Done()
			<-start
			for range snapshotsPerReader {
				actors := test.Actors()
				if actors == nil {
					errs <- fmt.Errorf("Actors returned a nil snapshot")
					return
				}
				for i, actor := range actors {
					if actor == nil {
						errs <- fmt.Errorf("snapshot contains a nil actor at index %d", i)
						return
					}
					if i > 0 && actors[i-1].Name() >= actor.Name() {
						errs <- fmt.Errorf("snapshot is not strictly sorted: %q before %q", actors[i-1].Name(), actor.Name())
						return
					}
				}
			}
		}()
	}

	var writerWG sync.WaitGroup
	for i := range actorCount * registrationsPerActor {
		writerWG.Add(1)
		go func() {
			defer writerWG.Done()
			ready.Done()
			<-start
			test.ActorCalled(fmt.Sprintf("Actor-%02d", i%actorCount))
		}()
	}

	ready.Wait()
	close(start)
	writerWG.Wait()
	readerWG.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	actors := test.Actors()
	require.Len(t, actors, actorCount)
	for i, actor := range actors {
		require.Equal(t, fmt.Sprintf("Actor-%02d", i), actor.Name())
	}
}

func TestFactTeardownErrorsContinueAndFailReportedResult(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	testContext := mocks.NewMockTestContext(ctrl)
	reporter := reportingMocks.NewMockReporter(ctrl)
	firstErr := errors.New("first teardown failed")
	lastErr := errors.New("last teardown failed")
	failed := false
	var teardownOrder []string

	testContext.EXPECT().Helper()
	testContext.EXPECT().Name().Return("FactTeardownErrors")
	testContext.EXPECT().Cleanup(gomock.Any())
	reporter.EXPECT().OnTestStart("FactTeardownErrors")
	gomock.InOrder(
		reporter.EXPECT().OnStepStart("Sam has first"),
		reporter.EXPECT().OnStepFinish(gomock.Any()),
		reporter.EXPECT().OnStepStart("Sam has middle"),
		reporter.EXPECT().OnStepFinish(gomock.Any()),
		reporter.EXPECT().OnStepStart("Sam has last"),
		reporter.EXPECT().OnStepFinish(gomock.Any()),
		reporter.EXPECT().OnStepStart("Sam tears down last"),
		reporter.EXPECT().OnStepFinish(gomock.Any()).Do(func(result reporting.TestResult) {
			require.EqualError(t, result.Error(), "last teardown failed")
		}),
		testContext.EXPECT().Errorf("Fact %q teardown failed for actor %q: %v", "last", "Sam", lastErr).Do(func(string, ...any) { failed = true }),
		reporter.EXPECT().OnStepStart("Sam tears down middle"),
		reporter.EXPECT().OnStepFinish(gomock.Any()),
		reporter.EXPECT().OnStepStart("Sam tears down first"),
		reporter.EXPECT().OnStepFinish(gomock.Any()).Do(func(result reporting.TestResult) {
			require.EqualError(t, result.Error(), "first teardown failed")
		}),
		testContext.EXPECT().Errorf("Fact %q teardown failed for actor %q: %v", "first", "Sam", firstErr).Do(func(string, ...any) { failed = true }),
		testContext.EXPECT().Failed().DoAndReturn(func() bool { return failed }),
		reporter.EXPECT().OnTestFinish(gomock.Any()).Do(func(result reporting.TestResult) {
			require.Equal(t, reporting.StatusFailed, result.Status())
			require.EqualError(t, result.Error(), "test failed")
		}),
	)

	test := NewVerityTest(testContext, Scene{Reporter: reporter})
	actor := test.ActorCalled("Sam")
	fact := func(name string, teardownErr error) core.Fact {
		return &callbackFact{
			description: name,
			setup:       func(context.Context, core.Actor) error { return nil },
			teardown: func(context.Context, core.Actor) error {
				teardownOrder = append(teardownOrder, name)
				return teardownErr
			},
		}
	}
	actor.Has(fact("first", firstErr), fact("middle", nil), fact("last", lastErr))

	test.Shutdown()

	require.Equal(t, []string{"last", "middle", "first"}, teardownOrder)
}

func TestActorFactsCleanupUsesLIFOAndRunsExactlyOnce(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	testContext := mocks.NewMockTestContext(ctrl)
	reporter := &countingReporter{}
	var cleanup func()

	testContext.EXPECT().Helper().Times(3)
	testContext.EXPECT().Name().Return("FactsCleanup")
	testContext.EXPECT().Cleanup(gomock.Any()).Do(func(callback func()) { cleanup = callback })
	testContext.EXPECT().Failed().Return(false)

	test := NewVerityTest(testContext, Scene{Reporter: reporter})
	actor := test.ActorCalled("Sam")
	var teardownOrder []string
	fact := func(name string) core.Fact {
		return &callbackFact{
			description: name,
			setup:       func(context.Context, core.Actor) error { return nil },
			teardown: func(context.Context, core.Actor) error {
				teardownOrder = append(teardownOrder, name)
				return nil
			},
		}
	}
	shared := fact("shared")
	actor.Has(fact("first"), shared, shared)

	cleanup()
	test.Shutdown()
	cleanup()

	require.Equal(t, []string{"shared", "shared", "first"}, teardownOrder)
	require.Equal(t, int64(1), reporter.finishCount.Load())
}

func TestVerityTestActors_ConcurrentWithShutdownReturnsAtomicSnapshots(t *testing.T) {
	t.Parallel()
	test := NewVerityTest(t, Scene{})
	const actorCount = 64
	const readers = 32
	const snapshotsPerReader = 256

	expected := make([]core.Actor, actorCount)
	for i := actorCount - 1; i >= 0; i-- {
		expected[i] = test.ActorCalled(fmt.Sprintf("Actor-%02d", i))
	}

	var ready sync.WaitGroup
	ready.Add(readers + 1)
	start := make(chan struct{})
	errCh := make(chan error, readers)

	var readersWG sync.WaitGroup
	for range readers {
		readersWG.Add(1)
		go func() {
			defer readersWG.Done()
			ready.Done()
			<-start

			for range snapshotsPerReader {
				actors := test.Actors()
				if actors == nil {
					errCh <- fmt.Errorf("Actors returned a nil snapshot")
					return
				}
				if len(actors) == 0 {
					continue
				}
				if len(actors) != len(expected) {
					errCh <- fmt.Errorf("snapshot contains %d actors, want either 0 or %d", len(actors), len(expected))
					return
				}
				for i, actor := range actors {
					if actor != expected[i] {
						errCh <- fmt.Errorf("snapshot actor %d is not the original sorted instance for %q", i, expected[i].Name())
						return
					}
				}
			}
		}()
	}

	shutdownDone := make(chan struct{})
	go func() {
		ready.Done()
		<-start
		test.Shutdown()
		close(shutdownDone)
	}()

	ready.Wait()
	close(start)
	readersWG.Wait()
	<-shutdownDone
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}

	actors := test.Actors()
	require.NotNil(t, actors)
	require.Empty(t, actors)
}
