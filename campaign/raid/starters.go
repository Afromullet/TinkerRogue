package raid

import (
	"fmt"

	"game_main/core/common"
	"game_main/core/coords"
	"game_main/mind/combatlifecycle"

	"github.com/bytearena/ecs"
)

// RaidCombatStarter prepares raid encounter combat.
// Calls SetupRaidFactions() to create factions and position squads,
// then returns a CombatSetup with a RaidEncounterResolver attached.
type RaidCombatStarter struct {
	RaidEntityID     ecs.EntityID
	GarrisonSquadIDs []ecs.EntityID
	DeployedSquadIDs []ecs.EntityID
	CombatPos        coords.LogicalPosition
	CommanderID      ecs.EntityID
	RoomNodeID       int
}

func (s *RaidCombatStarter) Prepare(manager *common.EntityManager) (*combatlifecycle.CombatSetup, func(), error) {
	if _, _, err := SetupRaidFactions(
		manager, s.RaidEntityID,
		s.GarrisonSquadIDs, s.DeployedSquadIDs, s.CombatPos,
	); err != nil {
		return nil, nil, fmt.Errorf("failed to setup raid factions: %w", err)
	}

	resolver := &RaidEncounterResolver{
		RaidState:  GetRaidState(manager),
		RoomNodeID: s.RoomNodeID,
	}

	// RaidEntityID doubles as the EncounterID; the raid state entity carries no
	// OverworldEncounterData, so EncounterService leaves it alone at exit.
	return &combatlifecycle.CombatSetup{
		EnemySquadIDs:  s.GarrisonSquadIDs,
		CombatPosition: s.CombatPos,
		EncounterID:    s.RaidEntityID,
		RosterOwnerID:  s.CommanderID,
		Type:           combatlifecycle.CombatTypeRaid,
		Resolver:       resolver,
	}, nil, nil
}
