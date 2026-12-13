package squadcommands

import (
	"fmt"
	"game_main/core/common"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// ChangeLeaderCommand changes the squad leader to a different unit
type ChangeLeaderCommand struct {
	manager     *common.EntityManager
	squadID     ecs.EntityID
	newLeaderID ecs.EntityID
}

func NewChangeLeaderCommand(
	manager *common.EntityManager,
	squadID ecs.EntityID,
	newLeaderID ecs.EntityID,
) *ChangeLeaderCommand {
	return &ChangeLeaderCommand{
		manager:     manager,
		squadID:     squadID,
		newLeaderID: newLeaderID,
	}
}

func (c *ChangeLeaderCommand) Validate() error {
	// Check squad exists
	if err := validateSquadExists(c.squadID, c.manager); err != nil {
		return err
	}

	// Check new leader is in squad
	if err := validateUnitInSquad(c.newLeaderID, c.squadID, c.manager); err != nil {
		return err
	}

	// Check new leader is not already the leader
	isLeader := c.manager.HasComponent(c.newLeaderID, squadcore.LeaderComponent)
	if isLeader {
		return fmt.Errorf("unit is already the leader")
	}

	return nil
}

func (c *ChangeLeaderCommand) Execute() error {
	// Remove leader component from the current leader (if any)
	if oldLeaderID := squadcore.GetLeaderID(c.squadID, c.manager); oldLeaderID != 0 {
		oldLeaderEntity := c.manager.FindEntityByID(oldLeaderID)
		if oldLeaderEntity != nil {
			squadcore.RemoveLeaderComponents(oldLeaderEntity)
		}
	}

	// Add leader component to new leader
	newLeaderEntity := c.manager.FindEntityByID(c.newLeaderID)
	if newLeaderEntity == nil {
		return fmt.Errorf("new leader entity not found")
	}

	squadcore.AddLeaderComponents(newLeaderEntity)

	// Update squad renderable to show the new leader's sprite
	squadEntity := squadcore.GetSquadEntity(c.squadID, c.manager)
	if squadEntity != nil {
		squadcore.SetSquadRenderableFromLeader(c.squadID, squadEntity, c.manager)
	}

	return nil
}

func (c *ChangeLeaderCommand) Description() string {
	newLeaderName := common.GetEntityName(c.manager, c.newLeaderID, "Unit")
	return fmt.Sprintf("Change leader to '%s'", newLeaderName)
}
