package combatstate

import (
	"game_main/core/common"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// Action state is what a squad can still do this turn. It is a component on the
// squad entity for as long as the squad is in combat (AddSquadToFaction adds it,
// RemoveCombatMembership removes it), so a squad has exactly one and looking it
// up is a component read.
//
// Movement is one fact: the allowance granted this turn and how much of it has
// been spent. "Movement remaining" and "has moved" are both read from those two
// numbers (MovementRemaining, HasMoved); neither is stored. All changes go
// through the functions below, so nothing outside this file writes the fields.

// GetActionState returns a squad's action state, or nil if the squad is not in combat.
func GetActionState(squadID ecs.EntityID, manager *common.EntityManager) *ActionStateData {
	return common.GetComponentTypeByID[*ActionStateData](manager, squadID, ActionStateComponent)
}

// EnsureActionState gives a squad an action state if it has none, with a full
// movement allowance and its action unused. A squad that already has one is left alone.
func EnsureActionState(squadID ecs.EntityID, manager *common.EntityManager) {
	entity := manager.FindEntityByID(squadID)
	if entity == nil || entity.HasComponent(ActionStateComponent) {
		return
	}
	entity.AddComponent(ActionStateComponent, &ActionStateData{
		MovementAllowance: squadcore.GetSquadMovementSpeedOrDefault(squadID, manager),
	})
}

// MovementRemaining returns the tiles a squad can still move this turn. A nil
// state (squad not in combat) has none.
func MovementRemaining(state *ActionStateData) int {
	if state == nil || state.MovementSpent >= state.MovementAllowance {
		return 0
	}
	return state.MovementAllowance - state.MovementSpent
}

// HasMoved reports whether a squad has spent any movement this turn.
func HasMoved(state *ActionStateData) bool {
	return state != nil && state.MovementSpent > 0
}

// CanSquadAct checks if a squad can still use its action this turn.
func CanSquadAct(squadID ecs.EntityID, manager *common.EntityManager) bool {
	state := GetActionState(squadID, manager)
	return state != nil && !state.HasActed
}

// CanSquadMove checks if a squad has any movement left this turn.
func CanSquadMove(squadID ecs.EntityID, manager *common.EntityManager) bool {
	return MovementRemaining(GetActionState(squadID, manager)) > 0
}

// IsTurnSpent reports whether a squad has used its action and has no movement
// left: there is nothing more it can do this turn.
func IsTurnSpent(squadID ecs.EntityID, manager *common.EntityManager) bool {
	state := GetActionState(squadID, manager)
	return state != nil && state.HasActed && MovementRemaining(state) == 0
}

// StartSquadTurn resets a squad's action state for a new turn: its action is
// available again and it gets a fresh movement allowance.
func StartSquadTurn(squadID ecs.EntityID, allowance int, manager *common.EntityManager) {
	if state := GetActionState(squadID, manager); state != nil {
		state.HasActed = false
		state.MovementAllowance = allowance
		state.MovementSpent = 0
	}
}

// MarkSquadAsActed marks a squad as having used its combat action.
func MarkSquadAsActed(squadID ecs.EntityID, manager *common.EntityManager) {
	if state := GetActionState(squadID, manager); state != nil {
		state.HasActed = true
	}
}

// RestoreAction gives a squad its action back (an artifact effect).
func RestoreAction(squadID ecs.EntityID, manager *common.EntityManager) {
	if state := GetActionState(squadID, manager); state != nil {
		state.HasActed = false
	}
}

// SpendMovement uses up tiles of a squad's movement, never more than it has left.
func SpendMovement(squadID ecs.EntityID, tiles int, manager *common.EntityManager) {
	state := GetActionState(squadID, manager)
	if state == nil || tiles <= 0 {
		return
	}
	if remaining := MovementRemaining(state); tiles > remaining {
		tiles = remaining
	}
	state.MovementSpent += tiles
}

// RefundMovement gives back tiles of movement a squad spent this turn (undoing a
// move). It cannot refund more than was spent.
func RefundMovement(squadID ecs.EntityID, tiles int, manager *common.EntityManager) {
	state := GetActionState(squadID, manager)
	if state == nil || tiles <= 0 {
		return
	}
	if tiles > state.MovementSpent {
		tiles = state.MovementSpent
	}
	state.MovementSpent -= tiles
}

// RefreshMovement gives a squad a fresh movement allowance, as if it had not
// moved this turn (an artifact effect).
func RefreshMovement(squadID ecs.EntityID, allowance int, manager *common.EntityManager) {
	if state := GetActionState(squadID, manager); state != nil {
		state.MovementAllowance = allowance
		state.MovementSpent = 0
	}
}

// ReduceMovement takes tiles off the movement a squad has left this turn, down
// to none. What the squad has already moved is not affected.
func ReduceMovement(squadID ecs.EntityID, tiles int, manager *common.EntityManager) {
	state := GetActionState(squadID, manager)
	if state == nil || tiles <= 0 {
		return
	}
	state.MovementAllowance -= tiles
	if state.MovementAllowance < state.MovementSpent {
		state.MovementAllowance = state.MovementSpent
	}
}

// EndSquadTurn uses up everything a squad has left this turn: its action and all
// remaining movement. Used when a squad passes and when an effect locks it.
func EndSquadTurn(squadID ecs.EntityID, manager *common.EntityManager) {
	if state := GetActionState(squadID, manager); state != nil {
		state.HasActed = true
		state.MovementSpent = state.MovementAllowance
	}
}
