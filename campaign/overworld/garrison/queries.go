package garrison

import (
	"slices"

	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/ids"
	"game_main/core/common"
	"game_main/core/coords"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// Garrison membership has one record: SquadData.GarrisonedAtNodeID on the squad.
// The node stores nothing, so "who garrisons this node" is a query over squads
// and cannot name a squad that no longer exists.

// SquadsAtNode returns the squads garrisoned at a node, in ID order.
func SquadsAtNode(manager *common.EntityManager, nodeID ecs.EntityID) []ecs.EntityID {
	if nodeID == 0 {
		return nil
	}
	var squadIDs []ecs.EntityID
	for _, squadID := range squadcore.FindAllSquads(manager) {
		squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent)
		if squadData != nil && squadData.GarrisonedAtNodeID == nodeID {
			squadIDs = append(squadIDs, squadID)
		}
	}
	slices.Sort(squadIDs)
	return squadIDs
}

// IsNodeGarrisoned returns true if at least one squad is garrisoned at the node.
func IsNodeGarrisoned(manager *common.EntityManager, nodeID ecs.EntityID) bool {
	return len(SquadsAtNode(manager, nodeID)) > 0
}

// GetAvailableSquadsForGarrison returns player squads that are not garrisoned and not deployed in combat.
func GetAvailableSquadsForGarrison(manager *common.EntityManager, playerEntityID ecs.EntityID) []ecs.EntityID {
	roster := rstr.GetPlayerSquadRoster(playerEntityID, manager)
	if roster == nil {
		return nil
	}

	available := make([]ecs.EntityID, 0)
	for _, squadID := range roster.OwnedSquads {
		squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent)
		if squadData == nil {
			continue
		}
		// Available if not garrisoned and not deployed in combat
		if squadData.GarrisonedAtNodeID == 0 && !squadData.IsDeployed {
			available = append(available, squadID)
		}
	}
	return available
}

// FindPlayerNodesNearFaction finds player-owned nodes adjacent to any tile in the given territory.
func FindPlayerNodesNearFaction(manager *common.EntityManager, factionTerritoryTiles []coords.LogicalPosition) []ecs.EntityID {
	// Build set of faction tiles for quick lookup
	factionTileSet := make(map[coords.LogicalPosition]bool, len(factionTerritoryTiles))
	for _, tile := range factionTerritoryTiles {
		factionTileSet[tile] = true
	}

	found := make([]ecs.EntityID, 0)

	for _, result := range core.OverworldNodeView.Get() {
		entity := result.Entity
		nodeData := common.GetComponentType[*core.OverworldNodeData](entity, core.OverworldNodeComponent)
		if nodeData == nil || !ids.IsFriendlyOwner(nodeData.OwnerID) {
			continue
		}

		pos := common.GetComponentType[*coords.LogicalPosition](entity, common.PositionComponent)
		if pos == nil {
			continue
		}

		nodeID := entity.GetID()

		// Check if any cardinal neighbor is a faction tile
		for _, adj := range core.GetCardinalNeighbors(*pos) {
			if factionTileSet[adj] {
				found = append(found, nodeID)
				break
			}
		}
	}

	return found
}
