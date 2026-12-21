package node

import (
	"fmt"

	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/ids"
	"game_main/core/common"
	"game_main/core/coords"

	"github.com/bytearena/ecs"
)

// CreateNodeParams contains all parameters needed to create a unified overworld node.
type CreateNodeParams struct {
	Position         coords.LogicalPosition
	NodeTypeID       ids.NodeTypeID
	OwnerID          ids.OwnerID
	InitialIntensity int
	EncounterID      ids.EncounterID
	CurrentTick      int64
}

// CreateNode creates a unified overworld node entity with position, node data, and influence.
// Returns the EntityID of the new node, or an error if the node type is unknown.
func CreateNode(manager *common.EntityManager, params CreateNodeParams) (ecs.EntityID, error) {
	nodeDef := core.GetNodeRegistry().GetNodeByID(params.NodeTypeID)
	if nodeDef == nil {
		return 0, fmt.Errorf("unknown node type ID: %q", params.NodeTypeID)
	}

	entity := manager.World.NewEntity()

	// Atomically add position component and register with position system
	manager.RegisterEntityPosition(entity, params.Position)

	// Determine growth fields from node definition (zero for non-threats)
	growthRate := 0.0
	if nodeDef.Category == core.NodeCategoryThreat {
		growthRate = nodeDef.BaseGrowthRate
	}

	// Add unified node data
	entity.AddComponent(core.OverworldNodeComponent, &core.OverworldNodeData{
		NodeID:         entity.GetID(),
		NodeTypeID:     params.NodeTypeID,
		Category:       nodeDef.Category,
		OwnerID:        params.OwnerID,
		EncounterID:    params.EncounterID,
		Intensity:      params.InitialIntensity,
		GrowthProgress: 0.0,
		GrowthRate:     growthRate,
		IsContained:    false,
		CreatedTick:    params.CurrentTick,
	})

	// Add influence component
	radius := nodeDef.BaseRadius
	if nodeDef.Category == core.NodeCategoryThreat {
		radius += params.InitialIntensity
	}

	entity.AddComponent(core.InfluenceComponent, &core.InfluenceData{
		Radius: radius,
	})

	return entity.GetID(), nil
}

// CreatePlayerNode places a new player-owned node. It is the entry point for
// player placement and enforces the placement rules itself (walkable, unoccupied
// tile; node limit; range from commanderPos or an existing player node; a known
// node type the player can afford), then spends the cost and creates the node.
// The placement screen's own validation is for feedback only.
//
// commanderPos is the selected commander's position, used for the range rule
// (nil if there is none; placement must then be in range of an existing node).
func CreatePlayerNode(manager *common.EntityManager, pos coords.LogicalPosition, nodeTypeID ids.NodeTypeID, currentTick int64, playerEntityID ecs.EntityID, commanderPos *coords.LogicalPosition) (ecs.EntityID, error) {
	if check := ValidatePlayerPlacementWithCost(manager, pos, commanderPos, playerEntityID, nodeTypeID); !check.Valid {
		return 0, fmt.Errorf("cannot place node: %s", check.Reason)
	}

	// Validation guarantees the definition and the stockpile exist and the cost is affordable.
	nodeDef := core.GetNodeRegistry().GetNodeByID(nodeTypeID)
	stockpile := common.GetResourceStockpile(playerEntityID, manager)
	if err := core.SpendResources(stockpile, nodeDef.Cost); err != nil {
		return 0, fmt.Errorf("cannot place node: %w", err)
	}

	entityID, err := CreateNode(manager, CreateNodeParams{
		Position:    pos,
		NodeTypeID:  nodeTypeID,
		OwnerID:     ids.OwnerPlayer,
		CurrentTick: currentTick,
	})
	if err != nil {
		return 0, err
	}

	core.LogEvent(core.EventPlayerNodePlaced, currentTick, entityID,
		fmt.Sprintf("Player node '%s' placed at (%d, %d)",
			nodeTypeID, pos.X, pos.Y), nil)

	return entityID, nil
}

// DestroyNode removes a unified overworld node from the world.
func DestroyNode(manager *common.EntityManager, entity *ecs.Entity) {
	pos := common.GetComponentType[*coords.LogicalPosition](entity, common.PositionComponent)

	if pos != nil {
		manager.CleanDisposeEntity(entity, pos)
	} else {
		manager.World.DisposeEntities(entity)
	}
}
