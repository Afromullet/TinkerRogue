package encounter

import (
	"game_main/core/coords"
	"game_main/mind/combatlifecycle"

	"github.com/bytearena/ecs"
)

// Combat resolution constants
const (
	EnemiesPerIntensityPoint = 5 // Every 5 enemies killed = 1 intensity reduction
	DefeatIntensityGrowth    = 1 // Threat grows by 1 intensity on player defeat
)

// ModeCoordinator defines the narrow interface for encounter→combat mode transitions.
// Decoupled from GUI types — uses only primitives and coords.
type ModeCoordinator interface {
	ResetTacticalState()
	EnterCombatMode() error
	GetPlayerEntityID() ecs.EntityID
	GetPlayerPosition() *coords.LogicalPosition
}

// ActiveEncounter holds context for the currently active encounter.
// Setup carries the per-encounter handoff packet built by the starter
// (EncounterID, EnemySquadIDs, Type, Resolver, etc.) — accessed via
// the explicit Setup field so origin stays visible at the call site.
type ActiveEncounter struct {
	Setup combatlifecycle.CombatSetup

	// Player's original location before teleporting to the encounter (restored after combat).
	OriginalPlayerPosition coords.LogicalPosition

	// PlayerEntityID is the player entity (owns resource stockpile).
	// Populated by TransitionToCombat after the mode coordinator provides it.
	PlayerEntityID ecs.EntityID
}

// SpawnResult holds the output of SpawnCombatEntities.
type SpawnResult struct {
	EnemySquadIDs []ecs.EntityID
}

// EncounterController is the GUI's command/query port onto EncounterService.
// EncounterService structurally satisfies this interface — pass it directly.
// Not a callback mechanism; for post-combat listener hooks see
// EncounterService.SetPostCombatCallback.
type EncounterController interface {
	ExitCombat(reason combatlifecycle.CombatExitReason, result *combatlifecycle.EncounterOutcome, teardown combatlifecycle.CombatTeardown)
	GetCurrentEncounterID() ecs.EntityID
	// PostCombatReturnMode returns the mode key to enter when the active encounter's
	// combat ends, or "" for the default. Read it before ExitCombat, which clears
	// the active encounter.
	PostCombatReturnMode() string
}
