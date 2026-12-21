package combatlifecycle

import (
	"fmt"

	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/powers/spells"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// enrollSquadInFaction brings a squad into a combat faction:
// 1. AddSquadToFaction (faction membership, action state, map position)
// 2. EnsureUnitPositions (all units get positions at squad location)
// 3. spells.EnsureSquadMana (a mana pool for a squad that can cast and has none)
//
// Internal helper for EnrollSquadsAtPositions.
func enrollSquadInFaction(
	manager *common.EntityManager,
	factionID, squadID ecs.EntityID,
	pos coords.LogicalPosition,
) error {
	if err := combatstate.AddSquadToFaction(manager, factionID, squadID, pos); err != nil {
		return err
	}

	EnsureUnitPositions(manager, squadID, pos)

	// A squad whose leader can cast gets its mana pool here if it has none yet
	// (squads formed after game start, or given a casting leader later).
	spells.EnsureSquadMana(squadID, manager)

	return nil
}

// CreateFactionPair creates the player faction and the enemy faction for an
// encounter. Used by all combat setup paths (overworld, garrison, raid).
func CreateFactionPair(
	manager *common.EntityManager,
	playerName, enemyName string,
	encounterID ecs.EntityID,
) (playerFactionID, enemyFactionID ecs.EntityID) {
	return combatstate.CreateStandardFactions(manager, playerName, enemyName, encounterID)
}

// EnrollSquadsAtPositions enrolls multiple squads into a faction at given positions.
// Positions and squadIDs must be the same length.
// Deployment status (SquadData.IsDeployed) is the caller's policy — use
// MarkSquadsDeployed separately if the squads should be marked deployed.
func EnrollSquadsAtPositions(
	manager *common.EntityManager,
	factionID ecs.EntityID,
	squadIDs []ecs.EntityID,
	positions []coords.LogicalPosition,
) error {
	if len(squadIDs) != len(positions) {
		return fmt.Errorf("squad count (%d) != position count (%d)", len(squadIDs), len(positions))
	}
	for i, squadID := range squadIDs {
		if err := enrollSquadInFaction(manager, factionID, squadID, positions[i]); err != nil {
			return fmt.Errorf("failed to enroll squad %d: %w", squadID, err)
		}
	}
	return nil
}

// MarkSquadsDeployed sets SquadData.IsDeployed = true on each squad.
// Use after EnrollSquadsAtPositions for squads that weren't already deployed
// (garrison defenders, raid player squads). Squads already marked deployed
// (e.g. overworld player rosters) do not need this call.
func MarkSquadsDeployed(manager *common.EntityManager, squadIDs []ecs.EntityID) {
	for _, squadID := range squadIDs {
		squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent)
		if squadData != nil {
			squadData.IsDeployed = true
		}
	}
}

// EnsureUnitPositions ensures all units in a squad have position components.
// Units that already have positions are moved to the squad position.
// Units without positions get a new position component created.
func EnsureUnitPositions(manager *common.EntityManager, squadID ecs.EntityID, squadPos coords.LogicalPosition) {
	unitIDs := squadcore.GetUnitIDsInSquad(squadID, manager)
	for _, unitID := range unitIDs {
		unitEntity := manager.FindEntityByID(unitID)
		if unitEntity == nil {
			continue
		}

		unitPos := common.GetComponentType[*coords.LogicalPosition](unitEntity, common.PositionComponent)
		if unitPos != nil {
			manager.MoveEntity(unitID, unitEntity, *unitPos, squadPos)
		} else {
			manager.RegisterEntityPosition(unitEntity, squadPos)
		}
	}
}
