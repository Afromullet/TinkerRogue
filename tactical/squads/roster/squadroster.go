package roster

import (
	"fmt"
	"game_main/core/common"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// SquadRosterComponent marks the SquadRoster component
var SquadRosterComponent *ecs.Component

// SquadRoster tracks squads owned by the player
type SquadRoster struct {
	OwnedSquads []ecs.EntityID // All squads owned by player
	MaxSquads   int            // Maximum squads player can own
}

// NewSquadRoster creates a new squad roster with a maximum capacity
func NewSquadRoster(maxSquads int) *SquadRoster {
	return &SquadRoster{
		OwnedSquads: make([]ecs.EntityID, 0),
		MaxSquads:   maxSquads,
	}
}

// CanAddSquad checks if roster has space for another squad
func (sr *SquadRoster) CanAddSquad() bool {
	return len(sr.OwnedSquads) < sr.MaxSquads
}

// AddSquad adds a squad to the roster
func (sr *SquadRoster) AddSquad(squadID ecs.EntityID) error {
	if !sr.CanAddSquad() {
		return fmt.Errorf("squad roster is full: %d/%d squads", len(sr.OwnedSquads), sr.MaxSquads)
	}

	for _, id := range sr.OwnedSquads {
		if id == squadID {
			return fmt.Errorf("squad %d already in roster", squadID)
		}
	}

	sr.OwnedSquads = append(sr.OwnedSquads, squadID)
	return nil
}

// GetSquadCount returns current/max squad counts
func (sr *SquadRoster) GetSquadCount() (int, int) {
	return len(sr.OwnedSquads), sr.MaxSquads
}

// GetDeployedSquads returns IDs of all squads that are currently deployed
func (sr *SquadRoster) GetDeployedSquads(manager *common.EntityManager) []ecs.EntityID {
	result := make([]ecs.EntityID, 0)
	for _, squadID := range sr.OwnedSquads {
		squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent)
		if squadData != nil && squadData.IsDeployed {
			result = append(result, squadID)
		}
	}
	return result
}

// GetPlayerSquadRoster retrieves player's squad roster from ECS
func GetPlayerSquadRoster(playerID ecs.EntityID, manager *common.EntityManager) *SquadRoster {
	return common.GetComponentTypeByID[*SquadRoster](manager, playerID, SquadRosterComponent)
}

// FindSquadOwner returns the entity whose SquadRoster contains the squad (a
// commander, or the player in modes without commanders), or 0 if nobody owns it.
// Ownership is the roster entry itself; nothing else stores it.
func FindSquadOwner(squadID ecs.EntityID, manager *common.EntityManager) ecs.EntityID {
	for _, result := range manager.World.Query(squadRosterTag) {
		roster := common.GetComponentType[*SquadRoster](result.Entity, SquadRosterComponent)
		if roster == nil {
			continue
		}
		for _, id := range roster.OwnedSquads {
			if id == squadID {
				return result.Entity.GetID()
			}
		}
	}
	return 0
}
