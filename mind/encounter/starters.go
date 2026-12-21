package encounter

import (
	"fmt"

	"game_main/campaign/overworld/garrison"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/mind/combatlifecycle"
	"game_main/mind/spawning"

	"github.com/bytearena/ecs"
)

// OverworldCombatStarter prepares standard overworld threat encounters.
// Validates the encounter entity and spawns combat entities via SpawnCombatEntities.
type OverworldCombatStarter struct {
	EncounterID   ecs.EntityID
	PlayerPos     coords.LogicalPosition
	RosterOwnerID ecs.EntityID
}

func (s *OverworldCombatStarter) Prepare(manager *common.EntityManager) (*combatlifecycle.CombatSetup, func(), error) {
	encounterData, err := validateEncounterEntity(manager, s.EncounterID)
	if err != nil {
		return nil, nil, err
	}

	spawnResult, err := SpawnCombatEntities(manager, s.RosterOwnerID, s.PlayerPos, encounterData, s.EncounterID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to spawn enemies: %w", err)
	}
	threatNodeID := encounterData.ThreatNodeID
	enemySquadIDs := spawnResult.EnemySquadIDs

	// Debug encounters (no threat node) get a nil resolver — no resolution needed.
	var resolver combatlifecycle.CombatResolver
	if threatNodeID != 0 {
		resolver = &OverworldCombatResolver{
			ThreatNodeID:      threatNodeID,
			EnemySquadIDs:     enemySquadIDs,
			EnemyUnitsAtStart: countLivingUnits(manager, enemySquadIDs),
		}
	}

	return &combatlifecycle.CombatSetup{
		EnemySquadIDs:  enemySquadIDs,
		CombatPosition: s.PlayerPos,
		EncounterID:    s.EncounterID,
		RosterOwnerID:  s.RosterOwnerID,
		Type:           combatlifecycle.CombatTypeOverworld,
		Resolver:       resolver,
	}, nil, nil
}

// GarrisonDefenseStarter prepares garrison defense encounters.
// The garrison squads defend; attackers are generated via power budget against them.
type GarrisonDefenseStarter struct {
	EncounterID  ecs.EntityID
	TargetNodeID ecs.EntityID
}

func (s *GarrisonDefenseStarter) Prepare(manager *common.EntityManager) (*combatlifecycle.CombatSetup, func(), error) {
	encounterData, err := validateEncounterEntity(manager, s.EncounterID)
	if err != nil {
		return nil, nil, err
	}

	garrisonSquads := garrison.SquadsAtNode(manager, s.TargetNodeID)
	if len(garrisonSquads) == 0 {
		return nil, nil, fmt.Errorf("no garrison at node %d", s.TargetNodeID)
	}

	nodeEntity := manager.FindEntityByID(s.TargetNodeID)
	if nodeEntity == nil {
		return nil, nil, fmt.Errorf("node entity %d not found", s.TargetNodeID)
	}
	nodePos := common.GetComponentType[*coords.LogicalPosition](nodeEntity, common.PositionComponent)
	if nodePos == nil {
		return nil, nil, fmt.Errorf("node %d has no position", s.TargetNodeID)
	}

	garrisonPositions := spawning.GeneratePlayerSquadPositions(*nodePos, len(garrisonSquads))

	enemyIDs, enemyPositions, err := spawning.GenerateAttackerSquads(manager, *nodePos, garrisonSquads, encounterData)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate attackers: %w", err)
	}

	spawnResult, err := assembleCombatFactions(
		manager, s.EncounterID,
		"Garrison Defense", "Attacking Forces",
		garrisonSquads, enemyIDs,
		garrisonPositions, enemyPositions,
		true,
	)
	if err != nil {
		return nil, nil, err
	}

	resolver := &GarrisonDefenseResolver{
		DefendedNodeID:       s.TargetNodeID,
		AttackingFactionType: encounterData.AttackingFactionType,
	}

	return &combatlifecycle.CombatSetup{
		EnemySquadIDs:  spawnResult.EnemySquadIDs,
		CombatPosition: *nodePos,
		EncounterID:    s.EncounterID,
		RosterOwnerID:  0,
		Type:           combatlifecycle.CombatTypeGarrisonDefense,
		DefendedNodeID: s.TargetNodeID,
		Resolver:       resolver,
	}, nil, nil
}
