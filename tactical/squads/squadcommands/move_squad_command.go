package squadcommands

import (
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatcore"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// MoveSquadCommand moves a squad to a new position in combat
// Captures old position and ActionState for undo
type MoveSquadCommand struct {
	entityManager  *common.EntityManager
	movementSystem *combatcore.CombatMovementSystem
	squadID        ecs.EntityID
	newPosition    coords.LogicalPosition

	// Captured state for undo
	oldPosition   coords.LogicalPosition
	squadName     string
	movementSpent int // tiles this move cost; refunded on undo
}

// NewMoveSquadCommand creates a new move squad command
func NewMoveSquadCommand(
	manager *common.EntityManager,
	movementSystem *combatcore.CombatMovementSystem,
	squadID ecs.EntityID,
	newPosition coords.LogicalPosition,
) *MoveSquadCommand {
	return &MoveSquadCommand{
		entityManager:  manager,
		movementSystem: movementSystem,
		squadID:        squadID,
		newPosition:    newPosition,
	}
}

// Validate checks if the squad can be moved
func (cmd *MoveSquadCommand) Validate() error {
	// Check if squad exists
	if err := validateSquadExists(cmd.squadID, cmd.entityManager); err != nil {
		return err
	}

	// Validate position is within reasonable bounds (optional - could check map bounds)
	if cmd.newPosition.X < 0 || cmd.newPosition.Y < 0 {
		return fmt.Errorf("invalid position (%d, %d)", cmd.newPosition.X, cmd.newPosition.Y)
	}

	return nil
}

// Execute moves the squad to the new position
func (cmd *MoveSquadCommand) Execute() error {
	// Get squad entity
	squadEntity, err := getSquadOrError(cmd.squadID, cmd.entityManager)
	if err != nil {
		return err
	}

	// Get squad name for description
	squadData, err := getSquadDataOrError(squadEntity)
	if err == nil {
		cmd.squadName = squadData.Name
	} else {
		cmd.squadName = "Unknown Squad"
	}

	// Capture old position
	posPtr := common.GetComponentType[*coords.LogicalPosition](squadEntity, common.PositionComponent)
	if posPtr == nil {
		return fmt.Errorf("squad has no position component")
	}
	cmd.oldPosition = *posPtr

	// Note the movement left before the move; the difference afterwards is what
	// the move cost, and that is what undo gives back.
	before := combatstate.MovementRemaining(combatstate.GetActionState(cmd.squadID, cmd.entityManager))

	// Delegate to CombatMovementSystem (SINGLE SOURCE OF TRUTH)
	err = cmd.movementSystem.MoveSquad(cmd.squadID, cmd.newPosition)
	if err != nil {
		return fmt.Errorf("movement system failed: %w", err)
	}
	cmd.movementSpent = before - combatstate.MovementRemaining(combatstate.GetActionState(cmd.squadID, cmd.entityManager))

	return nil
}

// Undo restores the squad to its old position
func (cmd *MoveSquadCommand) Undo() error {
	// Get squad entity
	squadEntity, err := getSquadOrError(cmd.squadID, cmd.entityManager)
	if err != nil {
		return err
	}

	// Get current position before undo
	posPtr := common.GetComponentType[*coords.LogicalPosition](squadEntity, common.PositionComponent)
	if posPtr == nil {
		return fmt.Errorf("squad has no position component")
	}
	currentPos := *posPtr

	// Move squad and all members back to old position atomically
	// Use EntityManager directly (no validation for undo - we're restoring known-good state)
	unitIDs := squadcore.GetUnitIDsInSquad(cmd.squadID, cmd.entityManager)
	if err := cmd.entityManager.MoveSquadAndMembers(
		cmd.squadID,
		squadEntity,
		unitIDs,
		currentPos,
		cmd.oldPosition,
	); err != nil {
		return fmt.Errorf("failed to undo squad move: %w", err)
	}

	// Give back the movement the move cost. "Has moved" follows from it.
	combatstate.RefundMovement(cmd.squadID, cmd.movementSpent, cmd.entityManager)

	return nil
}

// Description returns a human-readable description
func (cmd *MoveSquadCommand) Description() string {
	return fmt.Sprintf("Move %s from (%d, %d) to (%d, %d)",
		cmd.squadName,
		cmd.oldPosition.X, cmd.oldPosition.Y,
		cmd.newPosition.X, cmd.newPosition.Y)
}
