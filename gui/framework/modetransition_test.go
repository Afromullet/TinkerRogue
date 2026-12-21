package framework

import (
	"testing"

	"github.com/ebitenui/ebitenui"
	"github.com/hajimehoshi/ebiten/v2"
)

// fakeMode records its Enter and Exit calls.
type fakeMode struct {
	name   ModeName
	events *[]string
}

func (m *fakeMode) Initialize(ctx *UIContext) error { return nil }
func (m *fakeMode) Enter(fromMode UIMode) error {
	*m.events = append(*m.events, "enter "+string(m.name))
	return nil
}
func (m *fakeMode) Exit(toMode UIMode) error {
	*m.events = append(*m.events, "exit "+string(m.name))
	return nil
}
func (m *fakeMode) Update(deltaTime float64) error          { return nil }
func (m *fakeMode) Render(screen *ebiten.Image)             {}
func (m *fakeMode) HandleInput(inputState *InputState) bool { return false }
func (m *fakeMode) GetEbitenUI() *ebitenui.UI               { return nil }
func (m *fakeMode) GetModeName() ModeName                   { return m.name }

// newTestCoordinator registers exploration and combat in the tactical context
// and the overworld mode in the overworld context.
func newTestCoordinator(t *testing.T) (*GameModeCoordinator, *[]string) {
	t.Helper()
	events := &[]string{}
	coordinator := NewGameModeCoordinator(&UIContext{})
	for _, name := range []ModeName{ModeExploration, ModeCombat} {
		if err := coordinator.RegisterTacticalMode(&fakeMode{name: name, events: events}); err != nil {
			t.Fatal(err)
		}
	}
	if err := coordinator.RegisterOverworldMode(&fakeMode{name: ModeOverworld, events: events}); err != nil {
		t.Fatal(err)
	}
	return coordinator, events
}

func assertEvents(t *testing.T, got *[]string, want ...string) {
	t.Helper()
	if len(*got) != len(want) {
		t.Fatalf("events = %v, want %v", *got, want)
	}
	for i := range want {
		if (*got)[i] != want[i] {
			t.Fatalf("events = %v, want %v", *got, want)
		}
	}
	*got = (*got)[:0]
}

// Switching context calls Exit on the mode being left at the time it is left,
// and exactly once: coming back does not exit it again.
func TestContextSwitch_ExitsTheModeBeingLeft(t *testing.T) {
	coordinator, events := newTestCoordinator(t)

	if err := coordinator.ReturnToOverworld(ModeOverworld); err != nil {
		t.Fatal(err)
	}
	assertEvents(t, events, "enter overworld")

	if err := coordinator.EnterTactical(ModeCombat); err != nil {
		t.Fatal(err)
	}
	assertEvents(t, events, "exit overworld", "enter combat")

	if err := coordinator.ReturnToOverworld(ModeOverworld); err != nil {
		t.Fatal(err)
	}
	assertEvents(t, events, "exit combat", "enter overworld")

	// Back in tactical: combat was already exited, so only exploration enters.
	if err := coordinator.EnterTactical(ModeExploration); err != nil {
		t.Fatal(err)
	}
	assertEvents(t, events, "exit overworld", "enter exploration")
}

// A mode that is not registered in the target context is an error, and the
// game stays where it was with nothing exited.
func TestContextSwitch_UnknownModeChangesNothing(t *testing.T) {
	coordinator, events := newTestCoordinator(t)
	if err := coordinator.EnterTactical(ModeExploration); err != nil {
		t.Fatal(err)
	}
	assertEvents(t, events, "enter exploration")

	if err := coordinator.ReturnToOverworld(ModeSquadEditor); err == nil {
		t.Fatal("switching to an unregistered mode did not return an error")
	}
	assertEvents(t, events)
	if coordinator.GetCurrentContext() != ContextTactical {
		t.Errorf("context = %v after a failed switch, want tactical", coordinator.GetCurrentContext())
	}
	if got := coordinator.GetCurrentMode().GetModeName(); got != ModeExploration {
		t.Errorf("current mode = %q after a failed switch, want exploration", got)
	}
}

// Asking for a mode by name reports whether the mode exists.
func TestRequestModeTransition(t *testing.T) {
	coordinator, events := newTestCoordinator(t)
	manager := coordinator.GetTacticalManager()
	if err := manager.SetMode(ModeExploration); err != nil {
		t.Fatal(err)
	}
	assertEvents(t, events, "enter exploration")

	if manager.RequestModeTransition(ModeOverworld, "test") {
		t.Error("request for a mode registered in the other context was accepted")
	}
	if manager.pendingTransition != nil {
		t.Error("a refused request left a pending transition")
	}

	if !manager.RequestModeTransition(ModeCombat, "test") {
		t.Fatal("request for a registered mode was refused")
	}
	if manager.pendingTransition == nil || manager.pendingTransition.ToMode.GetModeName() != ModeCombat {
		t.Error("accepted request did not queue the transition")
	}
}
