package framework

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// pressed builds the input for one frame in which key P and both mouse buttons
// were just pressed.
func pressed() *InputState {
	return &InputState{
		KeysPressed:      map[ebiten.Key]bool{ebiten.KeyP: true},
		KeysJustPressed:  map[ebiten.Key]bool{ebiten.KeyP: true},
		KeysJustReleased: map[ebiten.Key]bool{},
		mouseJustPressedButtons: map[ebiten.MouseButton]bool{
			ebiten.MouseButtonLeft:  true,
			ebiten.MouseButtonRight: true,
		},
		ActionsActive: map[InputAction]bool{},
	}
}

func resolve(state *InputState) map[InputAction]bool {
	bindings := NewActionMap("test").
		Bind(ebiten.KeyP, ActionUnitPurchase).
		BindMapMouse(ebiten.MouseButtonLeft, ActionMouseClick).
		BindMouse(ebiten.MouseButtonRight, ActionRemoveUnit)
	bindings.ResolveInto(state.ActionsActive, state)
	return state.ActionsActive
}

func TestResolve_NothingGated(t *testing.T) {
	got := resolve(pressed())
	for _, action := range []InputAction{ActionUnitPurchase, ActionMouseClick, ActionRemoveUnit} {
		if !got[action] {
			t.Errorf("action %v did not fire with nothing gating input", action)
		}
	}
}

// Typing a name that contains a hotkey letter must not fire the hotkey (bug G2).
func TestResolve_TextEntrySuspendsKeyActions(t *testing.T) {
	state := pressed()
	state.TextEntryActive = true
	got := resolve(state)
	if got[ActionUnitPurchase] {
		t.Error("key action fired while a text field had focus")
	}
	if !got[ActionMouseClick] || !got[ActionRemoveUnit] {
		t.Error("mouse actions should still fire while a text field has focus")
	}
}

// A click on a panel is not also a click on the map behind it (bug G3). A mouse
// binding that is not map-only still fires: the mode draws its own targets on
// top of a panel.
func TestResolve_PointerOverUISuspendsMapClicks(t *testing.T) {
	state := pressed()
	state.PointerOverUI = true
	got := resolve(state)
	if got[ActionMouseClick] {
		t.Error("map click fired while the pointer was over a UI widget")
	}
	if !got[ActionRemoveUnit] {
		t.Error("ordinary mouse binding did not fire over the UI")
	}
	if !got[ActionUnitPurchase] {
		t.Error("key action did not fire while the pointer was over the UI")
	}
}

func TestResolve_OpenDialogSuspendsEverything(t *testing.T) {
	state := pressed()
	state.DialogOpen = true
	if got := resolve(state); len(got) != 0 {
		t.Errorf("actions fired under a modal dialog: %v", got)
	}
}

// The combat input mode is one value: entering a mode leaves the previous one,
// and leaving a mode that is not current changes nothing.
func TestTacticalState_InputModesAreExclusive(t *testing.T) {
	state := NewTacticalState()
	state.EnterInputMode(CombatInputMove)
	state.EnterInputMode(CombatInputSpell)
	if state.InInputMode(CombatInputMove) || !state.InInputMode(CombatInputSpell) {
		t.Fatalf("input mode = %v, want spell only", state.InputMode)
	}

	state.LeaveInputMode(CombatInputMove) // a late close of the previous mode
	if !state.InInputMode(CombatInputSpell) {
		t.Error("leaving a mode that was not current cancelled the current one")
	}

	state.LeaveInputMode(CombatInputSpell)
	if !state.InInputMode(CombatInputNormal) {
		t.Errorf("input mode after leaving = %v, want normal", state.InputMode)
	}

	state.EnterInputMode(CombatInputInspect)
	state.Reset()
	if !state.InInputMode(CombatInputNormal) {
		t.Error("Reset did not return to normal input")
	}
}
