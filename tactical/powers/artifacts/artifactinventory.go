package artifacts

import (
	"game_main/core/common"

	"github.com/bytearena/ecs"
)

// NewArtifactInventory creates a new empty artifact inventory with the given capacity.
func NewArtifactInventory(maxArtifacts int) *ArtifactInventoryData {
	return &ArtifactInventoryData{
		Owned:        make(map[string]int),
		MaxArtifacts: maxArtifacts,
	}
}

// totalInstanceCount returns the total number of artifact instances across all definition IDs.
func totalInstanceCount(inv *ArtifactInventoryData) int {
	count := 0
	for _, copies := range inv.Owned {
		count += copies
	}
	return count
}

// GetPlayerArtifactInventory returns the ArtifactInventoryData for the given player entity.
func GetPlayerArtifactInventory(playerID ecs.EntityID, manager *common.EntityManager) *ArtifactInventoryData {
	return common.GetComponentTypeByID[*ArtifactInventoryData](manager, playerID, ArtifactInventoryComponent)
}
