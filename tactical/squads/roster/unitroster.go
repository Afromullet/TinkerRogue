// Package roster records what the player owns: which unit entities (UnitRoster,
// on the player entity) and which squads (SquadRoster, on a commander entity).
//
// Ownership is the only fact stored here. Everything else about an owned unit is
// read from the unit itself: its type from UnitTypeComponent, whether it is in a
// squad from SquadMemberComponent. Nothing in this package has to be told when a
// unit joins or leaves a squad.
package roster

import (
	"fmt"
	"game_main/core/common"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// UnitRosterComponent marks the UnitRoster component
var UnitRosterComponent *ecs.Component

// UnitRoster is the list of unit entities the player owns.
type UnitRoster struct {
	UnitIDs  []ecs.EntityID // Owned units, in the order they were acquired
	MaxUnits int            // Maximum number of units player can own
}

// NewUnitRoster creates a new unit roster with a maximum capacity
func NewUnitRoster(maxUnits int) *UnitRoster {
	return &UnitRoster{
		UnitIDs:  make([]ecs.EntityID, 0),
		MaxUnits: maxUnits,
	}
}

// CanAddUnit checks if roster has space for another unit
func (ur *UnitRoster) CanAddUnit() bool {
	return len(ur.UnitIDs) < ur.MaxUnits
}

// Owns reports whether the unit is in the roster.
func (ur *UnitRoster) Owns(unitID ecs.EntityID) bool {
	for _, id := range ur.UnitIDs {
		if id == unitID {
			return true
		}
	}
	return false
}

// AddUnit records ownership of a unit. Adding a unit that is already owned is an error.
func (ur *UnitRoster) AddUnit(unitID ecs.EntityID) error {
	if ur.Owns(unitID) {
		return fmt.Errorf("unit %d already in roster", unitID)
	}
	if !ur.CanAddUnit() {
		return fmt.Errorf("roster is full: %d/%d units", len(ur.UnitIDs), ur.MaxUnits)
	}
	ur.UnitIDs = append(ur.UnitIDs, unitID)
	return nil
}

// RemoveUnit removes a unit from the roster. Returns false if it was not owned.
func (ur *UnitRoster) RemoveUnit(unitID ecs.EntityID) bool {
	for i, id := range ur.UnitIDs {
		if id == unitID {
			ur.UnitIDs = append(ur.UnitIDs[:i], ur.UnitIDs[i+1:]...)
			return true
		}
	}
	return false
}

// GetUnitCount returns current/max unit counts
func (ur *UnitRoster) GetUnitCount() (int, int) {
	return len(ur.UnitIDs), ur.MaxUnits
}

// CountByType returns how many units of a type the player owns and how many of
// those are available (not in a squad).
func (ur *UnitRoster) CountByType(unitType string, manager *common.EntityManager) (owned, available int) {
	for _, id := range ur.UnitIDs {
		if squadcore.GetUnitType(id, manager) != unitType {
			continue
		}
		owned++
		if IsUnitAvailable(manager, id) {
			available++
		}
	}
	return owned, available
}

// RosterUnitEntry represents a single available unit for display in the roster list
type RosterUnitEntry struct {
	ID           ecs.EntityID
	Name         string
	TemplateName string
}

// GetAvailableUnitDetails returns one entry per owned unit that is not in a
// squad, in roster order.
func (ur *UnitRoster) GetAvailableUnitDetails(manager *common.EntityManager) []RosterUnitEntry {
	var results []RosterUnitEntry
	for _, id := range ur.UnitIDs {
		if !IsUnitAvailable(manager, id) {
			continue
		}
		results = append(results, RosterUnitEntry{
			ID:           id,
			Name:         common.GetEntityName(manager, id, "Unknown"),
			TemplateName: squadcore.GetUnitType(id, manager),
		})
	}
	return results
}

// IsUnitAvailable reports whether a unit exists and is not assigned to a squad.
func IsUnitAvailable(manager *common.EntityManager, unitID ecs.EntityID) bool {
	return manager.FindEntityByID(unitID) != nil &&
		!manager.HasComponent(unitID, squadcore.SquadMemberComponent)
}

// GetPlayerRoster retrieves player's unit roster from ECS
func GetPlayerRoster(playerID ecs.EntityID, manager *common.EntityManager) *UnitRoster {
	return common.GetComponentTypeByID[*UnitRoster](manager, playerID, UnitRosterComponent)
}

// RegisterSquadUnitsInRoster records ownership of every unit in a squad that the
// roster does not already own.
func RegisterSquadUnitsInRoster(roster *UnitRoster, squadID ecs.EntityID, manager *common.EntityManager) error {
	for _, unitID := range squadcore.GetUnitIDsInSquad(squadID, manager) {
		if roster.Owns(unitID) {
			continue
		}
		if err := roster.AddUnit(unitID); err != nil {
			return fmt.Errorf("failed to register unit %d: %w", unitID, err)
		}
	}
	return nil
}

// PruneDisposed drops owned IDs whose entity no longer exists, from every unit
// roster and every squad roster in the world. Call it after anything that can
// dispose owned units or squads (combat is the one that does). Returns how many
// IDs were dropped.
func PruneDisposed(manager *common.EntityManager) int {
	pruned := 0
	keepLiving := func(ids []ecs.EntityID) []ecs.EntityID {
		kept := ids[:0]
		for _, id := range ids {
			if manager.FindEntityByID(id) != nil {
				kept = append(kept, id)
			} else {
				pruned++
			}
		}
		return kept
	}

	for _, result := range manager.World.Query(unitRosterTag) {
		if roster := common.GetComponentType[*UnitRoster](result.Entity, UnitRosterComponent); roster != nil {
			roster.UnitIDs = keepLiving(roster.UnitIDs)
		}
	}
	for _, result := range manager.World.Query(squadRosterTag) {
		if roster := common.GetComponentType[*SquadRoster](result.Entity, SquadRosterComponent); roster != nil {
			roster.OwnedSquads = keepLiving(roster.OwnedSquads)
		}
	}
	return pruned
}
