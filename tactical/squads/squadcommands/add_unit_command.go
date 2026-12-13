package squadcommands

import (
	"fmt"
	"game_main/core/common"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// AddUnitCommand places one specific unit from the player's roster into a squad
// at a grid position. The unit is named by entity ID, so the unit placed is the
// unit that was chosen.
type AddUnitCommand struct {
	manager  *common.EntityManager
	playerID ecs.EntityID
	squadID  ecs.EntityID
	unitID   ecs.EntityID
	gridRow  int
	gridCol  int
}

func NewAddUnitCommand(
	manager *common.EntityManager,
	playerID ecs.EntityID,
	squadID ecs.EntityID,
	unitID ecs.EntityID,
	gridRow int,
	gridCol int,
) *AddUnitCommand {
	return &AddUnitCommand{
		manager:  manager,
		playerID: playerID,
		squadID:  squadID,
		unitID:   unitID,
		gridRow:  gridRow,
		gridCol:  gridCol,
	}
}

func (c *AddUnitCommand) Validate() error {
	// Check squad exists
	if err := validateSquadExists(c.squadID, c.manager); err != nil {
		return err
	}

	// Check roster exists
	roster, err := getPlayerRosterOrError(c.playerID, c.manager)
	if err != nil {
		return err
	}

	// Check the unit is the player's and is free
	if !roster.Owns(c.unitID) {
		return fmt.Errorf("unit %d is not in the roster", c.unitID)
	}
	if !rstr.IsUnitAvailable(c.manager, c.unitID) {
		return fmt.Errorf("unit %d is not available (already in a squad, or no longer exists)", c.unitID)
	}

	// Validate grid position
	if err := validateGridPosition(c.gridRow, c.gridCol); err != nil {
		return err
	}

	// Check if position is occupied
	return validateGridPositionNotOccupied(c.squadID, c.gridRow, c.gridCol, c.manager, 0)
}

func (c *AddUnitCommand) Execute() error {
	if err := squadcore.PlaceUnitInSquad(c.squadID, c.unitID, c.manager, c.gridRow, c.gridCol); err != nil {
		return fmt.Errorf("failed to place unit in squad: %w", err)
	}
	return nil
}

func (c *AddUnitCommand) Description() string {
	return fmt.Sprintf("Add %s to squad at [%d,%d]", common.GetEntityName(c.manager, c.unitID, "unit"), c.gridRow, c.gridCol)
}
