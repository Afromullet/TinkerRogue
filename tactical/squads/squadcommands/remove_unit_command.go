package squadcommands

import (
	"fmt"
	"game_main/core/common"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// RemoveUnitCommand removes a unit from a squad and returns it to the roster.
// The entity is NOT disposed — it stays alive in the ECS world for re-assignment.
type RemoveUnitCommand struct {
	manager  *common.EntityManager
	playerID ecs.EntityID
	squadID  ecs.EntityID
	unitID   ecs.EntityID
}

func NewRemoveUnitCommand(
	manager *common.EntityManager,
	playerID ecs.EntityID,
	squadID ecs.EntityID,
	unitID ecs.EntityID,
) *RemoveUnitCommand {
	return &RemoveUnitCommand{
		manager:  manager,
		playerID: playerID,
		squadID:  squadID,
		unitID:   unitID,
	}
}

func (c *RemoveUnitCommand) Validate() error {
	// Check squad exists
	if err := validateSquadExists(c.squadID, c.manager); err != nil {
		return err
	}

	// Check unit is in squad
	if err := validateUnitInSquad(c.unitID, c.squadID, c.manager); err != nil {
		return err
	}

	// Check unit is not the leader
	isLeader := c.manager.HasComponent(c.unitID, squadcore.LeaderComponent)
	if isLeader {
		return fmt.Errorf("cannot remove squad leader")
	}

	return nil
}

func (c *RemoveUnitCommand) Execute() error {
	roster, err := getPlayerRosterOrError(c.playerID, c.manager)
	if err != nil {
		return err
	}

	return rstr.UnassignUnitFromSquad(roster, c.unitID, c.squadID, c.manager)
}

func (c *RemoveUnitCommand) Description() string {
	return "Remove unit from squad"
}
