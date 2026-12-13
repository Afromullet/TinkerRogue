package encounter

import (
	"fmt"

	"game_main/campaign/overworld/core"
	"game_main/core/common"
	"game_main/mind/combatlifecycle"
	rstr "game_main/tactical/squads/roster"

	"github.com/bytearena/ecs"
)

// EncounterService coordinates the encounter lifecycle: it validates the
// combat transition, tracks the active encounter, and fires the post-combat
// callback after exit orchestration.
//
// What it DOESN'T do (handled by other systems):
// - Create encounter entities (TriggerCombatFromThreat handles this)
// - Setup combat (SpawnCombatEntities in this package handles this)
type EncounterService struct {
	manager         *common.EntityManager
	modeCoordinator ModeCoordinator

	// Current encounter tracking
	activeEncounter *ActiveEncounter

	// postCombatCallback is called after ExitCombat finishes processing.
	// Registered/unregistered by external systems (e.g., RaidRunner) to receive combat results.
	// resolution is the output of the setup.Resolver (nil if no resolver ran).
	//
	// SINGLE-SUBSCRIBER BY DESIGN. Do not add a second consumer without first promoting
	// this field to a slice — last-write-wins semantics would silently drop one of them.
	// All combat types flow through this channel, so subscribers must filter for the
	// combat types they care about (see RaidRunner's raidEntityID + RaidActive guard).
	postCombatCallback func(reason combatlifecycle.CombatExitReason, outcome *combatlifecycle.EncounterOutcome, resolution *combatlifecycle.ResolutionResult)
}

// NewEncounterService creates a new encounter coordinator
func NewEncounterService(
	manager *common.EntityManager,
	modeCoordinator ModeCoordinator,
) *EncounterService {
	return &EncounterService{
		manager:         manager,
		modeCoordinator: modeCoordinator,
		activeEncounter: nil,
	}
}

// === QUERY METHODS ===

// isEncounterActive returns true if an encounter is currently in progress
func (es *EncounterService) isEncounterActive() bool {
	return es.activeEncounter != nil
}

// GetCurrentEncounterID returns the currently active encounter ID (0 if none)
func (es *EncounterService) GetCurrentEncounterID() ecs.EntityID {
	if es.activeEncounter != nil {
		return es.activeEncounter.Setup.EncounterID
	}
	return 0
}

// PostCombatReturnMode returns the mode key the GUI should enter when the active
// encounter's combat ends ("" = default, or no encounter is active). Derived from
// the encounter's combat type, so it cannot be lost or go stale during the battle.
func (es *EncounterService) PostCombatReturnMode() string {
	if es.activeEncounter == nil {
		return ""
	}
	return es.activeEncounter.Setup.PostCombatReturnMode()
}

// SetPostCombatCallback sets a callback to receive combat results after ExitCombat completes.
// Only one callback is supported at a time (last call wins).
// The callback receives the exit reason, outcome, and the resolution result (nil if no resolver ran).
func (es *EncounterService) SetPostCombatCallback(fn func(combatlifecycle.CombatExitReason, *combatlifecycle.EncounterOutcome, *combatlifecycle.ResolutionResult)) {
	es.postCombatCallback = fn
}

// ClearPostCombatCallback removes the post-combat callback.
func (es *EncounterService) ClearPostCombatCallback() {
	es.postCombatCallback = nil
}

// ExitCombat is the single unified exit point for all combat endings.
// All paths (victory, defeat) MUST use this method. The GUI calls it explicitly
// from CombatTurnFlow.finishCombat when the battle is decided; it is not tied to
// any screen's Exit hook.
// Snapshots the active encounter, clears it, delegates orchestration to
// combatlifecycle.ExecuteCombatExit, disposes the encounter entity, then
// fires the post-combat callback for external listeners.
func (es *EncounterService) ExitCombat(
	reason combatlifecycle.CombatExitReason,
	result *combatlifecycle.EncounterOutcome,
	teardown combatlifecycle.CombatTeardown,
) {
	if es.activeEncounter == nil {
		return
	}

	// Snapshot per-encounter state before orchestration. PlayerSquadIDs is read
	// from the roster up front so the resolver sees a stable list.
	enc := *es.activeEncounter
	es.activeEncounter = nil
	ctx := combatlifecycle.ResolutionContext{
		Setup:                  enc.Setup,
		Reason:                 reason,
		Outcome:                result,
		PlayerEntityID:         enc.PlayerEntityID,
		PlayerSquadIDs:         es.collectPlayerSquadIDs(enc.Setup.RosterOwnerID),
		OriginalPlayerPosition: enc.OriginalPlayerPosition,
	}

	hooks := NewEncounterExitHooks(es.modeCoordinator)

	resolution := combatlifecycle.ExecuteCombatExit(es.manager, ctx, hooks, teardown)

	es.disposeEncounterEntity(enc.Setup.EncounterID)

	// Combat disposes dead units and destroyed squads. Drop them from the rosters
	// here, in the one exit path every battle takes, so ownership lists never
	// carry IDs of entities that no longer exist.
	rstr.PruneDisposed(es.manager)

	if es.postCombatCallback != nil {
		es.postCombatCallback(reason, result, resolution)
	}
}

// disposeEncounterEntity removes the parameter-object entity created by the
// Trigger* functions once combat is over. Raid encounters reuse the raid
// state entity as their EncounterID and carry no OverworldEncounterData, so
// only entities that actually hold that component are disposed.
func (es *EncounterService) disposeEncounterEntity(encounterID ecs.EntityID) {
	if encounterID == 0 {
		return
	}
	entity := es.manager.FindEntityByID(encounterID)
	if entity == nil || !entity.HasComponent(core.OverworldEncounterComponent) {
		return
	}
	es.manager.World.DisposeEntities(entity)
}

// TransitionToCombat performs the shared combat mode transition.
// Called by combatlifecycle.ExecuteCombatStart after Prepare() succeeds.
// Satisfies combatlifecycle.CombatTransitioner via structural typing.
func (es *EncounterService) TransitionToCombat(setup *combatlifecycle.CombatSetup) error {
	if es.isEncounterActive() {
		return fmt.Errorf("encounter already in progress")
	}

	if es.modeCoordinator == nil {
		return fmt.Errorf("mode coordinator unavailable for combat transition")
	}

	// Save player's original position before teleporting to encounter
	pos := es.modeCoordinator.GetPlayerPosition()
	if pos == nil {
		return fmt.Errorf("player position unavailable for combat transition")
	}
	originalPlayerPos := *pos

	// Setup tactical state for GUI handoff to CombatMode
	es.modeCoordinator.ResetTacticalState()

	// Move player camera to encounter position so map zooms correctly
	*pos = setup.CombatPosition

	// Transition to combat mode
	if err := es.modeCoordinator.EnterCombatMode(); err != nil {
		return fmt.Errorf("failed to enter combat mode: %w", err)
	}

	playerEntityID := es.modeCoordinator.GetPlayerEntityID()

	es.activeEncounter = &ActiveEncounter{
		Setup:                  *setup,
		OriginalPlayerPosition: originalPlayerPos,
		PlayerEntityID:         playerEntityID,
	}

	return nil
}

// collectPlayerSquadIDs reads the commander's owned-squad list from the roster.
// Used to populate ResolutionContext.PlayerSquadIDs in ExitCombat. Returns nil
// when the roster is missing or empty (e.g., garrison defense, debug encounters).
func (es *EncounterService) collectPlayerSquadIDs(rosterOwnerID ecs.EntityID) []ecs.EntityID {
	roster := rstr.GetPlayerSquadRoster(rosterOwnerID, es.manager)
	if roster != nil && len(roster.OwnedSquads) > 0 {
		return roster.OwnedSquads
	}
	return nil
}
