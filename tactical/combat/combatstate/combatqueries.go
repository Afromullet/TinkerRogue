package combatstate

import (
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// IsCombatActive returns true if there is an active combat, i.e. a TurnState
// entity exists. Combat teardown disposes it.
func IsCombatActive(manager *common.EntityManager) bool {
	return len(manager.World.Query(TurnStateTag)) > 0
}

// GetCurrentFaction returns the faction whose turn it is, or 0 if no combat is active.
func GetCurrentFaction(manager *common.EntityManager) ecs.EntityID {
	results := manager.World.Query(TurnStateTag)
	if len(results) == 0 {
		return 0
	}
	turnState := common.GetComponentType[*TurnStateData](results[0].Entity, TurnStateComponent)
	if turnState == nil || turnState.CurrentTurnIndex < 0 || turnState.CurrentTurnIndex >= len(turnState.TurnOrder) {
		return 0
	}
	return turnState.TurnOrder[turnState.CurrentTurnIndex]
}

// GetSquadFaction returns the faction ID for a squad in combat.
// Returns 0 if squad is not in combat (doesn't have FactionMembershipComponent).
func GetSquadFaction(squadID ecs.EntityID, manager *common.EntityManager) ecs.EntityID {
	entity := manager.FindEntityByID(squadID)
	if entity == nil {
		return 0
	}

	combatFaction := common.GetComponentType[*CombatFactionData](entity, FactionMembershipComponent)
	if combatFaction == nil {
		return 0
	}

	return combatFaction.FactionID
}

// GetSquadMapPosition returns the current map position of a squad
func GetSquadMapPosition(squadID ecs.EntityID, manager *common.EntityManager) (coords.LogicalPosition, error) {
	entity := manager.FindEntityByID(squadID)
	if entity == nil {
		return coords.LogicalPosition{}, fmt.Errorf("squad %d not found", squadID)
	}

	pos := common.GetComponentType[*coords.LogicalPosition](entity, common.PositionComponent)
	if pos == nil {
		return coords.LogicalPosition{}, fmt.Errorf("squad %d has no position", squadID)
	}
	return *pos, nil
}

// GetAllFactions returns all factions in the combat system.
// Uses package-level ecs.View for zero-allocation reads.
func GetAllFactions(manager *common.EntityManager) []ecs.EntityID {
	var factionIDs []ecs.EntityID

	for _, result := range factionView.Get() {
		factionIDs = append(factionIDs, result.Entity.GetID())
	}

	return factionIDs
}

// GetFactionsForEncounter returns all faction IDs that belong to the given encounter.
// Uses the package-level faction view; safe to call from any package that needs
// encounter-scoped faction enumeration.
func GetFactionsForEncounter(encounterID ecs.EntityID) []ecs.EntityID {
	var factionIDs []ecs.EntityID
	for _, result := range factionView.Get() {
		factionData := common.GetComponentType[*FactionData](result.Entity, CombatFactionComponent)
		if factionData != nil && factionData.EncounterID == encounterID {
			factionIDs = append(factionIDs, factionData.FactionID)
		}
	}
	return factionIDs
}

// GetSquadsForFaction returns all squads owned by a faction.
// Uses package-level ecs.View for zero-allocation reads.
func GetSquadsForFaction(factionID ecs.EntityID, manager *common.EntityManager) []ecs.EntityID {
	var squadIDs []ecs.EntityID

	for _, result := range combatSquadView.Get() {
		combatFaction := common.GetComponentType[*CombatFactionData](result.Entity, FactionMembershipComponent)
		if combatFaction != nil && combatFaction.FactionID == factionID {
			squadIDs = append(squadIDs, result.Entity.GetID())
		}
	}

	return squadIDs
}

// GetActiveSquadsForFaction returns all non-destroyed squads owned by a faction.
// This filters out destroyed squads, eliminating the need for callers to check IsSquadDestroyed.
func GetActiveSquadsForFaction(factionID ecs.EntityID, manager *common.EntityManager) []ecs.EntityID {
	all := GetSquadsForFaction(factionID, manager)
	active := make([]ecs.EntityID, 0, len(all))
	for _, squadID := range all {
		if !squadcore.IsSquadDestroyed(squadID, manager) {
			active = append(active, squadID)
		}
	}
	return active
}

// GetSquadAtPosition returns the squad entity ID at the given position.
// Uses PositionSystem for O(1) lookup instead of iterating all squads.
// Returns 0 if no combat squad at position or squad is destroyed.
func GetSquadAtPosition(pos coords.LogicalPosition, manager *common.EntityManager) ecs.EntityID {
	entityIDs := common.GlobalPositionSystem.GetAllEntityIDsAt(pos)
	for _, entityID := range entityIDs {
		if !IsSquad(entityID, manager) {
			continue
		}
		if !squadcore.IsSquadDestroyed(entityID, manager) {
			return entityID
		}
	}
	return 0
}

// IsSquad checks if an entity ID represents a squad in combat
func IsSquad(entityID ecs.EntityID, manager *common.EntityManager) bool {
	entity := manager.FindEntityByID(entityID)
	if entity == nil {
		return false
	}

	combatFaction := common.GetComponentType[*CombatFactionData](entity, FactionMembershipComponent)
	return combatFaction != nil
}

// ========================================
// ZONE OF CONTROL QUERIES
// ========================================

// IsInZoneOfControl returns true if the squad has any adjacent (Chebyshev distance 1)
// non-destroyed enemy squad. This is a spatial query computed on demand.
func IsInZoneOfControl(squadID ecs.EntityID, manager *common.EntityManager) bool {
	squadPos, err := GetSquadMapPosition(squadID, manager)
	if err != nil {
		return false
	}
	squadFaction := GetSquadFaction(squadID, manager)
	if squadFaction == 0 {
		return false
	}

	nearbyEntities := common.GlobalPositionSystem.GetEntitiesInRadius(squadPos, 1)
	for _, entityID := range nearbyEntities {
		if entityID == squadID {
			continue
		}
		if !IsSquad(entityID, manager) {
			continue
		}
		if squadcore.IsSquadDestroyed(entityID, manager) {
			continue
		}
		entityFaction := GetSquadFaction(entityID, manager)
		if entityFaction != 0 && entityFaction != squadFaction {
			return true
		}
	}
	return false
}

// GetEffectiveMovementRange returns the effective movement range for a squad,
// accounting for Zone of Control. If the squad is adjacent to an enemy, movement is capped to 1.
func GetEffectiveMovementRange(squadID ecs.EntityID, movementRemaining int, manager *common.EntityManager) int {
	if movementRemaining <= 1 {
		return movementRemaining
	}
	if IsInZoneOfControl(squadID, manager) {
		return 1
	}
	return movementRemaining
}

// ========================================
// UTILITY HELPERS
// ========================================

// ShuffleFactionOrder randomizes faction turn order using Fisher-Yates
func ShuffleFactionOrder(factionIDs []ecs.EntityID) {
	for i := len(factionIDs) - 1; i > 0; i-- {
		j := common.RandomInt(i + 1)
		factionIDs[i], factionIDs[j] = factionIDs[j], factionIDs[i]
	}
}
