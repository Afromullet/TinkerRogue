package artifacts

import (
	"sort"

	"game_main/core/common"
	"game_main/templates"

	"github.com/bytearena/ecs"
)

// GetEquipmentData returns the EquipmentData for a squad, or nil if none.
func GetEquipmentData(squadID ecs.EntityID, manager *common.EntityManager) *EquipmentData {
	return common.GetComponentTypeByID[*EquipmentData](manager, squadID, EquipmentComponent)
}

// GetArtifactDefinitions returns artifact definitions for all equipped artifacts on a squad.
func GetArtifactDefinitions(squadID ecs.EntityID, manager *common.EntityManager) []*templates.ArtifactDefinition {
	data := GetEquipmentData(squadID, manager)
	if data == nil {
		return nil
	}
	var defs []*templates.ArtifactDefinition
	for _, id := range data.EquippedArtifacts {
		def := templates.GetArtifactDefinition(id)
		if def != nil {
			defs = append(defs, def)
		}
	}
	return defs
}

// GetEquippedBehaviors returns the ArtifactBehavior instances for all equipped
// artifacts on a squad that have a registered behavior.
func GetEquippedBehaviors(squadID ecs.EntityID, manager *common.EntityManager) []ArtifactBehavior {
	var behaviors []ArtifactBehavior
	for _, def := range GetArtifactDefinitions(squadID, manager) {
		if def.Behavior == "" {
			continue
		}
		if b := GetBehavior(def.Behavior); b != nil {
			behaviors = append(behaviors, b)
		}
	}
	return behaviors
}

// HasArtifactBehavior returns true if any equipped artifact on the squad has the given behavior.
func HasArtifactBehavior(squadID ecs.EntityID, behavior string, manager *common.EntityManager) bool {
	for _, def := range GetArtifactDefinitions(squadID, manager) {
		if def.Behavior == behavior {
			return true
		}
	}
	return false
}

// GetFactionSquadWithBehavior returns the first squad with the given artifact behavior, or 0.
func GetFactionSquadWithBehavior(squadIDs []ecs.EntityID, behavior string, manager *common.EntityManager) ecs.EntityID {
	for _, sid := range squadIDs {
		if HasArtifactBehavior(sid, behavior, manager) {
			return sid
		}
	}
	return 0
}

// --- ArtifactInventoryData query functions (read-only) ---

// CanAddArtifact returns true if the inventory has room for another artifact instance.
func CanAddArtifact(inv *ArtifactInventoryData) bool {
	return totalInstanceCount(inv) < inv.MaxArtifacts
}

// OwnsArtifact returns true if the player owns at least one copy of the artifact.
func OwnsArtifact(inv *ArtifactInventoryData, artifactID string) bool {
	return inv.Owned[artifactID] > 0
}

// SquadsCarrying returns the squads that have the artifact equipped, in entity
// ID order. Only squads that still exist are found, so a copy carried by a squad
// that was destroyed is no longer carried by anyone: it is back in the inventory.
func SquadsCarrying(artifactID string, manager *common.EntityManager) []ecs.EntityID {
	var squadIDs []ecs.EntityID
	for _, result := range manager.World.Query(equipmentTag) {
		data := common.GetComponentType[*EquipmentData](result.Entity, EquipmentComponent)
		if data == nil {
			continue
		}
		for _, id := range data.EquippedArtifacts {
			if id == artifactID {
				squadIDs = append(squadIDs, result.Entity.GetID())
				break
			}
		}
	}
	sort.Slice(squadIDs, func(i, j int) bool { return squadIDs[i] < squadIDs[j] })
	return squadIDs
}

// IsArtifactAvailable returns true if the player owns a copy that no squad is carrying.
func IsArtifactAvailable(inv *ArtifactInventoryData, artifactID string, manager *common.EntityManager) bool {
	return inv.Owned[artifactID] > len(SquadsCarrying(artifactID, manager))
}

// GetArtifactCount returns (total copies owned, max capacity).
func GetArtifactCount(inv *ArtifactInventoryData) (int, int) {
	return totalInstanceCount(inv), inv.MaxArtifacts
}

// GetAllInstances returns one entry per owned copy for GUI display, sorted by
// artifact ID. Within an artifact the copies carried by squads come first (in
// squad ID order), then the available ones.
func GetAllInstances(inv *ArtifactInventoryData, manager *common.EntityManager) []ArtifactInstanceInfo {
	defIDs := make([]string, 0, len(inv.Owned))
	for defID := range inv.Owned {
		defIDs = append(defIDs, defID)
	}
	sort.Strings(defIDs)

	var result []ArtifactInstanceInfo
	for _, defID := range defIDs {
		carriers := SquadsCarrying(defID, manager)
		for i := 0; i < inv.Owned[defID]; i++ {
			info := ArtifactInstanceInfo{DefinitionID: defID, InstanceIndex: i + 1}
			if i < len(carriers) {
				info.EquippedOn = carriers[i]
			}
			result = append(result, info)
		}
	}
	return result
}

// GetInstanceCount returns the number of copies of a specific artifact owned.
func GetInstanceCount(inv *ArtifactInventoryData, artifactID string) int {
	return inv.Owned[artifactID]
}
