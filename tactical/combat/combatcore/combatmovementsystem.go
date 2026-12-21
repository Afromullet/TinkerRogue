package combatcore

import (
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

type CombatMovementSystem struct {
	manager   *common.EntityManager
	posSystem *common.PositionSystem // For O(1) collision detection

	// Post-move hook (fired after successful squad movement)
	onMoveComplete func(squadID ecs.EntityID)
}

// Constructor
func NewMovementSystem(manager *common.EntityManager, posSystem *common.PositionSystem) *CombatMovementSystem {
	return &CombatMovementSystem{
		manager:   manager,
		posSystem: posSystem,
	}
}

// SetOnMoveComplete sets the callback fired after a successful squad move.
func (cms *CombatMovementSystem) SetOnMoveComplete(fn func(ecs.EntityID)) {
	cms.onMoveComplete = fn
}

// GetSquadMovementSpeed delegates to squads package for consistent speed calculation
// Squad moves at the speed of its slowest living unit (Attributes.MovementSpeed)
func (ms *CombatMovementSystem) GetSquadMovementSpeed(squadID ecs.EntityID) int {
	return squadcore.GetSquadMovementSpeedOrDefault(squadID, ms.manager)
}

func (ms *CombatMovementSystem) CanMoveTo(squadID ecs.EntityID, targetPos coords.LogicalPosition) bool {
	// Check if tile is occupied using PositionSystem
	occupyingID := ms.posSystem.GetEntityIDAt(targetPos)
	if occupyingID == 0 {
		return true // Empty tile - can move
	}

	// Check if occupied by a squad (not terrain/item)
	if !combatstate.IsSquad(occupyingID, ms.manager) {
		return false // Occupied by terrain/obstacle
	}

	// Squads cannot occupy the same square as another squad, even friendlies
	return false
}

func (ms *CombatMovementSystem) MoveSquad(squadID ecs.EntityID, targetPos coords.LogicalPosition) error {

	actionState := combatstate.GetActionState(squadID, ms.manager)
	if actionState == nil {
		return fmt.Errorf("no action state for squad")
	}
	remaining := combatstate.MovementRemaining(actionState)
	if remaining <= 0 {
		return fmt.Errorf("squad has no movement remaining")
	}

	currentPos, err := combatstate.GetSquadMapPosition(squadID, ms.manager)
	if err != nil {
		return fmt.Errorf("cannot get current position: %w", err)
	}

	movementCost := currentPos.ChebyshevDistance(&targetPos)

	if remaining < movementCost {
		return fmt.Errorf("insufficient movement: need %d, have %d", movementCost, remaining)
	}

	// Zone of Control: a squad next to an enemy squad can move one tile at most.
	// Enforced here, not only when listing tiles, so every caller obeys it.
	if allowed := combatstate.GetEffectiveMovementRange(squadID, remaining, ms.manager); movementCost > allowed {
		return fmt.Errorf("zone of control: squad is adjacent to an enemy and can move %d tile(s), not %d", allowed, movementCost)
	}

	if !ms.CanMoveTo(squadID, targetPos) {
		return fmt.Errorf("cannot move to %v", targetPos)
	}

	// Get squad entity for movement
	squadEntity := ms.manager.FindEntityByID(squadID)
	if squadEntity == nil {
		return fmt.Errorf("squad entity not found")
	}

	// Get unit IDs for atomic squad+members movement
	unitIDs := squadcore.GetUnitIDsInSquad(squadID, ms.manager)

	// Move squad AND members atomically (updates both PositionComponent and PositionSystem)
	err = ms.manager.MoveSquadAndMembers(squadID, squadEntity, unitIDs, currentPos, targetPos)
	if err != nil {
		return fmt.Errorf("failed to move squad and members: %w", err)
	}

	combatstate.SpendMovement(squadID, movementCost, ms.manager)

	// Fire post-move hook
	if ms.onMoveComplete != nil {
		ms.onMoveComplete(squadID)
	}

	return nil
}

func (ms *CombatMovementSystem) GetValidMovementTiles(squadID ecs.EntityID) []coords.LogicalPosition {
	currentPos, err := combatstate.GetSquadMapPosition(squadID, ms.manager)
	if err != nil {
		return []coords.LogicalPosition{}
	}

	actionState := combatstate.GetActionState(squadID, ms.manager)
	if actionState == nil {
		return []coords.LogicalPosition{}
	}

	// Zone of Control: cap movement to 1 if adjacent to an enemy squad
	movementRange := combatstate.GetEffectiveMovementRange(squadID, combatstate.MovementRemaining(actionState), ms.manager)

	grid := common.GridMovement{
		CanEnter: func(p coords.LogicalPosition) bool {
			return ms.CanMoveTo(squadID, p)
		},
	}
	tiles := grid.ValidTilesInRange(currentPos, movementRange)
	if tiles == nil {
		return []coords.LogicalPosition{}
	}
	return tiles
}
