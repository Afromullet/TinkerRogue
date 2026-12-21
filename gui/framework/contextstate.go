package framework

import (
	"game_main/core/coords"
	"game_main/templates"

	"github.com/bytearena/ecs"
)

// CombatInputMode is what the player's clicks and keys currently mean in combat.
// The modes are mutually exclusive, so there is one value and not a flag per mode.
type CombatInputMode int

const (
	CombatInputNormal   CombatInputMode = iota // Select squads; click an enemy to attack
	CombatInputMove                            // Movement overlay showing; click a tile to move
	CombatInputSpell                           // Spell panel open or a spell being targeted
	CombatInputArtifact                        // Artifact panel open or an artifact being targeted
	CombatInputInspect                         // Click squads to view their formation
)

// TacticalState holds UI state for the tactical context
// This contains ONLY transient UI selection and mode state used during combat
//
// IMPORTANT: This is UI STATE ONLY - do not cache computed game data here
// - UI state: User selections, input mode, display preferences
// - Game state: Combat data, positions, stats (stored in ECS)
// - Computed data: Calculate on-demand from ECS via services
type TacticalState struct {
	// UI Selection State
	SelectedSquadID  ecs.EntityID // Currently selected squad
	SelectedTargetID ecs.EntityID // Target squad for attacks

	// InputMode is the current combat input mode. Change it through
	// EnterInputMode and LeaveInputMode.
	InputMode CombatInputMode

	ShowHealthBars bool // Whether health bars are displayed above squads

	SelectedSpellID          templates.SpellID // Which spell is being targeted (spell mode)
	SelectedArtifactBehavior string            // Which artifact behavior is being targeted (artifact mode)
}

// NewTacticalState creates a default tactical state
func NewTacticalState() *TacticalState {
	return &TacticalState{}
}

// InInputMode reports whether the given input mode is the current one.
func (ts *TacticalState) InInputMode(mode CombatInputMode) bool {
	return ts.InputMode == mode
}

// EnterInputMode makes mode the current input mode, leaving whichever was active.
func (ts *TacticalState) EnterInputMode(mode CombatInputMode) {
	ts.InputMode = mode
}

// LeaveInputMode returns to normal input if mode is the current one. Leaving a
// mode that is not active does nothing, so a panel closing late cannot cancel a
// mode entered after it.
func (ts *TacticalState) LeaveInputMode(mode CombatInputMode) {
	if ts.InputMode == mode {
		ts.InputMode = CombatInputNormal
	}
}

// Reset clears selection and input-mode state. Called when a battle starts and on
// every player End Turn, so it must hold nothing that has to survive a turn.
func (ts *TacticalState) Reset() {
	ts.SelectedSquadID = ecs.EntityID(0)
	ts.SelectedTargetID = ecs.EntityID(0)
	ts.InputMode = CombatInputNormal
	ts.ShowHealthBars = false
	ts.SelectedSpellID = ""
	ts.SelectedArtifactBehavior = ""
}

// OverworldState holds UI-specific state for the overworld context
// This contains ONLY transient UI selection and visualization state
//
// IMPORTANT: This is UI STATE ONLY - do not cache computed game data here
// - UI state: Camera position, selections, display toggles
// - Game state: Tick data, threats, travel (stored in ECS)
type OverworldState struct {
	SelectedNodeID ecs.EntityID // Currently selected node (threat or friendly)

	ShowInfluence bool // Toggle influence visualization

	// Commander UI state
	SelectedCommanderID ecs.EntityID             // Currently selected commander
	InMoveMode          bool                     // Movement overlay showing
	ValidMoveTiles      []coords.LogicalPosition // Cached valid tiles for movement
}

// NewOverworldState creates a default overworld state
func NewOverworldState() *OverworldState {
	return &OverworldState{
		SelectedNodeID:      0,
		ShowInfluence:       false,
		SelectedCommanderID: 0,
		InMoveMode:          false,
		ValidMoveTiles:      nil,
	}
}

// ExitMoveMode clears move mode state
func (os *OverworldState) ExitMoveMode() {
	os.InMoveMode = false
	os.ValidMoveTiles = nil
}

// ClearSelection clears the currently selected node
func (os *OverworldState) ClearSelection() {
	os.SelectedNodeID = 0
}

// HasSelection returns true if a node is currently selected
func (os *OverworldState) HasSelection() bool {
	return os.SelectedNodeID != 0
}
