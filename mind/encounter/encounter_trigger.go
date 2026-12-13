package encounter

import (
	"fmt"

	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/ids"
	"game_main/core/common"

	"github.com/bytearena/ecs"
)

// createEncounterEntity creates an encounter entity from OverworldEncounterData.
// This is the single place where encounter entities are born. EncounterService
// disposes the entity again when combat exits.
func createEncounterEntity(manager *common.EntityManager, data *core.OverworldEncounterData) ecs.EntityID {
	entity := manager.World.NewEntity()
	entity.AddComponent(core.OverworldEncounterComponent, data)
	return entity.GetID()
}

// TriggerRandomEncounter creates a debug encounter entity directly, bypassing threat-node lookup.
// ThreatNodeID 0 means the starter builds a nil resolver (no overworld side effects).
// Empty EncounterType makes spawning fall back to a random composition.
func TriggerRandomEncounter(manager *common.EntityManager, difficulty int) ecs.EntityID {
	return createEncounterEntity(manager, &core.OverworldEncounterData{
		Level:         difficulty,
		EncounterType: "",
		ThreatNodeID:  0,
	})
}

// TriggerCombatFromThreat initiates combat when player engages a threat.
// Bridges the overworld -> combat transition. Returns the created encounter ID.
func TriggerCombatFromThreat(
	manager *common.EntityManager,
	threatEntity *ecs.Entity,
) (ecs.EntityID, error) {
	nodeData := common.GetComponentType[*core.OverworldNodeData](threatEntity, core.OverworldNodeComponent)
	if nodeData == nil {
		return 0, fmt.Errorf("entity is not an overworld node")
	}

	selectedEncounter := core.GetNodeRegistry().GetEncounterByID(nodeData.EncounterID)
	if selectedEncounter == nil {
		return 0, fmt.Errorf("encounter %s not found for node", nodeData.EncounterID)
	}

	return createEncounterEntity(manager, &core.OverworldEncounterData{
		Level:         nodeData.Intensity,
		EncounterType: selectedEncounter.EncounterTypeID,
		ThreatNodeID:  nodeData.NodeID,
	}), nil
}

// TriggerGarrisonDefense creates an encounter entity for a garrison defense scenario.
// The attacking faction generates enemies via power budget. The garrison squads defend.
func TriggerGarrisonDefense(
	manager *common.EntityManager,
	targetNodeID ecs.EntityID,
	attackingFactionType core.FactionType,
	attackingStrength int,
) ecs.EntityID {
	encounterData := &core.OverworldEncounterData{
		Level:                1 + (attackingStrength / 20),
		EncounterType:        ids.EncounterTypeID(core.MapFactionToThreatType(attackingFactionType)),
		ThreatNodeID:         targetNodeID,
		AttackingFactionType: attackingFactionType,
	}

	return createEncounterEntity(manager, encounterData)
}
