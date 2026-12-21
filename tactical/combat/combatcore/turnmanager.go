package combatcore

import (
	"fmt"
	"game_main/core/common"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/powers/effects"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

type TurnManager struct {
	manager           *common.EntityManager
	turnStateEntityID ecs.EntityID

	// Post-turn hook (fired after successful turn end)
	onTurnEnd func(round int)

	// Post-reset hook (fired after ResetSquadActions completes for a faction)
	postResetHook func(factionID ecs.EntityID, squadIDs []ecs.EntityID)
}

func NewTurnManager(manager *common.EntityManager) *TurnManager {
	return &TurnManager{manager: manager}
}

// SetOnTurnEnd sets the callback fired after a successful turn end.
func (tm *TurnManager) SetOnTurnEnd(fn func(int)) {
	tm.onTurnEnd = fn
}

// SetPostResetHook sets the callback fired after ResetSquadActions completes for a faction.
func (tm *TurnManager) SetPostResetHook(fn func(factionID ecs.EntityID, squadIDs []ecs.EntityID)) {
	tm.postResetHook = fn
}

func (tm *TurnManager) InitializeCombat(factionIDs []ecs.EntityID) error {
	//Randomize turn order using Fisher-Yates shuffle
	turnOrder := make([]ecs.EntityID, len(factionIDs))
	copy(turnOrder, factionIDs)
	combatstate.ShuffleFactionOrder(turnOrder)

	turnEntity := tm.manager.World.NewEntity()
	turnEntity.AddComponent(combatstate.TurnStateComponent, &combatstate.TurnStateData{
		CurrentRound:     1,
		TurnOrder:        turnOrder,
		CurrentTurnIndex: 0,
	})

	// Cache the turn state entity ID to avoid O(n) queries
	tm.turnStateEntityID = turnEntity.GetID()

	// Every squad in combat has one action state (a component on the squad, added
	// when it joined its faction). This only covers squads enrolled some other way.
	for _, factionID := range factionIDs {
		for _, squadID := range combatstate.GetSquadsForFaction(factionID, tm.manager) {
			combatstate.EnsureActionState(squadID, tm.manager)
		}
	}

	// Reset actions for first faction
	firstFaction := turnOrder[0]
	tm.ResetSquadActions(firstFaction)

	return nil
}

func (tm *TurnManager) ResetSquadActions(factionID ecs.EntityID) error {
	factionSquads := combatstate.GetSquadsForFaction(factionID, tm.manager)

	for _, squadID := range factionSquads {
		if combatstate.GetActionState(squadID, tm.manager) == nil {
			continue
		}

		// Fresh action and a movement allowance from the squad's current speed
		combatstate.StartSquadTurn(squadID, squadcore.GetSquadMovementSpeedOrDefault(squadID, tm.manager), tm.manager)

		// Tick effects at start of turn (decrements duration, removes expired)
		unitIDs := squadcore.GetUnitIDsInSquad(squadID, tm.manager)
		effects.TickEffectsForUnits(unitIDs, tm.manager)
	}

	// Fire post-reset hook (e.g., artifact bonus movement)
	if tm.postResetHook != nil {
		tm.postResetHook(factionID, factionSquads)
	}

	return nil
}

// getTurnState retrieves the current turn state or returns nil if invalid
func (tm *TurnManager) getTurnState() *combatstate.TurnStateData {
	if tm.turnStateEntityID == 0 {
		return nil // No active combat
	}

	turnEntity := tm.manager.World.GetEntityByID(tm.turnStateEntityID)
	if turnEntity == nil {
		return nil // Entity not found
	}

	return common.GetComponentType[*combatstate.TurnStateData](turnEntity.Entity, combatstate.TurnStateComponent)
}

func (tm *TurnManager) GetCurrentFaction() ecs.EntityID {
	turnState := tm.getTurnState()
	if turnState == nil {
		return 0
	}

	// Return faction ID at current index
	currentIndex := turnState.CurrentTurnIndex
	if currentIndex < 0 || currentIndex >= len(turnState.TurnOrder) {
		return 0 // Invalid state
	}

	return turnState.TurnOrder[currentIndex]
}

func (tm *TurnManager) EndTurn() error {
	turnState := tm.getTurnState()
	if turnState == nil {
		return fmt.Errorf("no active combat")
	}

	turnState.CurrentTurnIndex++

	// Check for wraparound to start new round
	if turnState.CurrentTurnIndex >= len(turnState.TurnOrder) {
		turnState.CurrentTurnIndex = 0
		turnState.CurrentRound++
	}

	// Reset action states for the new faction's squads
	newFactionID := turnState.TurnOrder[turnState.CurrentTurnIndex]
	if err := tm.ResetSquadActions(newFactionID); err != nil {
		return fmt.Errorf("failed to reset squad actions: %w", err)
	}

	// Fire post-turn hook
	if tm.onTurnEnd != nil {
		tm.onTurnEnd(turnState.CurrentRound)
	}

	return nil
}

func (tm *TurnManager) GetCurrentRound() int {
	turnState := tm.getTurnState()
	if turnState == nil {
		return 0
	}
	return turnState.CurrentRound
}
