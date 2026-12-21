package garrison

import (
	"fmt"

	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/ids"
	"game_main/core/common"
	"game_main/core/coords"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"

	"github.com/bytearena/ecs"
)

// AssignSquadToNode assigns a player squad to garrison a node.
func AssignSquadToNode(manager *common.EntityManager, squadID ecs.EntityID, nodeID ecs.EntityID) error {
	// Validate node exists and is player-owned
	nodeEntity := manager.FindEntityByID(nodeID)
	if nodeEntity == nil {
		return fmt.Errorf("node entity %d not found", nodeID)
	}

	nodeData := common.GetComponentType[*core.OverworldNodeData](nodeEntity, core.OverworldNodeComponent)
	if nodeData == nil {
		return fmt.Errorf("entity %d is not an overworld node", nodeID)
	}

	if !ids.IsFriendlyOwner(nodeData.OwnerID) {
		return fmt.Errorf("cannot garrison node owned by %s", nodeData.OwnerID)
	}

	// Validate squad exists and is available
	squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent)
	if squadData == nil {
		return fmt.Errorf("squad %d not found", squadID)
	}

	if squadData.GarrisonedAtNodeID != 0 {
		return fmt.Errorf("squad %d is already garrisoned at node %d", squadID, squadData.GarrisonedAtNodeID)
	}

	if squadData.IsDeployed {
		return fmt.Errorf("squad %d is deployed in combat", squadID)
	}

	// Mark squad as garrisoned
	squadData.GarrisonedAtNodeID = nodeID

	// Log event
	core.LogEvent(core.EventGarrisonAssigned, core.GetCurrentTick(manager), nodeID,
		fmt.Sprintf("Squad %s assigned to garrison at node %d", squadData.Name, nodeID), nil)

	core.Debugf("Assigned squad %d (%s) to garrison at node %d", squadID, squadData.Name, nodeID)
	return nil
}

// RemoveSquadFromNode removes a squad from a node's garrison.
func RemoveSquadFromNode(manager *common.EntityManager, squadID ecs.EntityID, nodeID ecs.EntityID) error {
	squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent)
	if squadData == nil {
		return fmt.Errorf("squad %d not found", squadID)
	}
	if nodeID == 0 || squadData.GarrisonedAtNodeID != nodeID {
		return fmt.Errorf("squad %d is not garrisoned at node %d", squadID, nodeID)
	}

	squadData.GarrisonedAtNodeID = 0

	core.LogEvent(core.EventGarrisonRemoved, core.GetCurrentTick(manager), nodeID,
		fmt.Sprintf("Squad %d removed from garrison at node %d", squadID, nodeID), nil)

	return nil
}

// ReleaseGarrison empties a node's garrison: squads somebody owns (the player's)
// go back to being ordinary squads, and squads nobody owns (an NPC garrison,
// which exists only for its node) are disposed. Called when a node changes
// owner or is destroyed.
func ReleaseGarrison(manager *common.EntityManager, nodeID ecs.EntityID) {
	for _, squadID := range SquadsAtNode(manager, nodeID) {
		if rstr.FindSquadOwner(squadID, manager) == 0 {
			squadcore.DisposeSquadAndUnits(squadID, manager)
			continue
		}
		squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent)
		if squadData != nil {
			squadData.GarrisonedAtNodeID = 0
		}
	}
}

// CreateNPCGarrison creates NPC garrison squads at a node using power-budget generation.
// The squads are created from templates matching the faction type.
// This is called during Fortify by faction AI.
func CreateNPCGarrison(
	manager *common.EntityManager,
	nodeEntity *ecs.Entity,
	factionType core.FactionType,
	strength int,
) error {
	nodeData := common.GetComponentType[*core.OverworldNodeData](nodeEntity, core.OverworldNodeComponent)
	if nodeData == nil {
		return fmt.Errorf("entity is not an overworld node")
	}

	nodeID := nodeEntity.GetID()

	// Don't add garrison if already garrisoned
	if IsNodeGarrisoned(manager, nodeID) {
		return nil
	}

	// Create a single garrison squad using existing squad creation
	// Use faction-appropriate name and moderate power based on strength
	squadName := fmt.Sprintf("%s Garrison", factionType.String())
	squadLevel := 1 + (strength / 20) // Scale level with faction strength

	units := generateGarrisonUnits(factionType, squadLevel)
	if len(units) == 0 {
		return fmt.Errorf("no unit templates available for faction %s", factionType.String())
	}

	pos := common.GetComponentType[*coords.LogicalPosition](nodeEntity, common.PositionComponent)
	if pos == nil {
		return fmt.Errorf("node has no position")
	}

	squadID := squadcore.CreateSquad(manager, squadcore.SquadSpec{
		Name:     squadName,
		Position: *pos,
		Units:    units,
	})

	if squadID == 0 {
		return fmt.Errorf("failed to create garrison squad")
	}

	// The squad records where it is garrisoned; the node stores nothing
	if squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent); squadData != nil {
		squadData.GarrisonedAtNodeID = nodeID
	}

	core.LogEvent(core.EventGarrisonAssigned, core.GetCurrentTick(manager), nodeID,
		fmt.Sprintf("%s garrison created at node %d (squad %d)", factionType.String(), nodeID, squadID), nil)

	core.Debugf("Created NPC garrison at node %d: squad %d (%s)", nodeID, squadID, squadName)
	return nil
}

// garrisonLeaderLeadership is the Leadership given to an NPC garrison's leader.
const garrisonLeaderLeadership = 20

// generateGarrisonUnits picks 3-4 random units for an NPC garrison squad and lays
// them out on the squad grid. The first unit leads.
func generateGarrisonUnits(factionType core.FactionType, level int) []squadcore.UnitPlacement {
	pool := unitdefs.Units
	if len(pool) == 0 {
		return nil
	}

	count := 3 + common.RandomInt(2) // 3-4 units
	if count > len(pool) {
		count = len(pool)
	}

	layout := squadcore.NewSquadLayout()
	for layout.Len() < count {
		if !layout.Add(pool[common.RandomInt(len(pool))]) {
			break // grid is full for this unit's footprint
		}
	}
	layout.SetLeader(0, garrisonLeaderLeadership)
	return layout.Units()
}

// TransferNodeOwnership changes the owner of a node after a garrison defeat and
// releases whatever is left of the old owner's garrison, so no surviving squad
// stays marked as garrisoned at a node its side no longer holds.
func TransferNodeOwnership(manager *common.EntityManager, nodeID ecs.EntityID, newOwnerID ids.OwnerID) error {
	nodeEntity := manager.FindEntityByID(nodeID)
	if nodeEntity == nil {
		return fmt.Errorf("node entity %d not found", nodeID)
	}

	nodeData := common.GetComponentType[*core.OverworldNodeData](nodeEntity, core.OverworldNodeComponent)
	if nodeData == nil {
		return fmt.Errorf("entity %d is not an overworld node", nodeID)
	}

	oldOwner := nodeData.OwnerID
	nodeData.OwnerID = newOwnerID

	ReleaseGarrison(manager, nodeID)

	core.LogEvent(core.EventNodeCaptured, core.GetCurrentTick(manager), nodeID,
		fmt.Sprintf("Node %d captured: %s -> %s", nodeID, oldOwner, newOwnerID), nil)

	core.Debugf("Node %d ownership transferred: %s -> %s", nodeID, oldOwner, newOwnerID)
	return nil
}
