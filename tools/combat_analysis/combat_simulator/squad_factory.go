package simulator

import (
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"

	"github.com/bytearena/ecs"
)

// simLeaderLeadership is the Leadership given to simulated squad leaders, the same
// value the game gives the leaders of generated squads.
const simLeaderLeadership = 20

// ========================================
// SQUAD BUILDER
// Each factory below supplies a unit count and a per-slot selector; buildSquad
// lays the units out with squadcore.SquadLayout (as the game's generated squads
// are), picks a leader, and builds the squad with squadcore.CreateSquad, the same
// builder the game uses, with sprites turned off.
// ========================================

type squadConfig struct {
	unitCount  int
	selectUnit func(i int) unitdefs.UnitTemplate
}

func buildSquad(manager *common.EntityManager, name string, pos coords.LogicalPosition, cfg squadConfig) ecs.EntityID {
	leaderIdx := common.RandomInt(cfg.unitCount)
	layout := squadcore.NewSquadLayout()
	for i := 0; i < cfg.unitCount; i++ {
		if !layout.Add(cfg.selectUnit(i)) && i <= leaderIdx {
			leaderIdx-- // the unit before or at the leader's index was not placed
		}
	}
	if leaderIdx < 0 {
		leaderIdx = 0
	}
	layout.SetLeader(leaderIdx, simLeaderLeadership)
	return createSimSquad(manager, name, pos, layout.Units())
}

// createSimSquad builds a squad headlessly through the game's squad builder.
func createSimSquad(manager *common.EntityManager, name string, pos coords.LogicalPosition, units []squadcore.UnitPlacement) ecs.EntityID {
	return squadcore.CreateSquad(manager, squadcore.SquadSpec{
		Name:      name,
		Position:  pos,
		Units:     units,
		NoSprites: true,
	})
}

// filterUnits returns all unit templates from unitdefs.Units that satisfy the predicate.
// Replaces the prior per-attribute filterUnitsByAttackRange/filterUnitsByAttackType/filterUnitsByRole helpers.
func filterUnits(predicate func(unitdefs.UnitTemplate) bool) []unitdefs.UnitTemplate {
	var filtered []unitdefs.UnitTemplate
	for _, unit := range unitdefs.Units {
		if predicate(unit) {
			filtered = append(filtered, unit)
		}
	}
	return filtered
}

// ========================================
// SQUAD FACTORY FUNCTIONS
// Random squads for the legacy scenarios.
// ========================================

// createBalancedSquad mirrors initialplayersquads.go:createBalancedSquad.
// Picks from Units[i%len(Units)] with balanced formation positions.
func createBalancedSquad(manager *common.EntityManager, squadName string, worldPos coords.LogicalPosition) ecs.EntityID {
	pool := unitdefs.Units
	maxUnits := 5
	if len(pool) < maxUnits {
		maxUnits = len(pool)
	}
	return buildSquad(manager, squadName, worldPos, squadConfig{
		unitCount:  maxUnits,
		selectUnit: func(i int) unitdefs.UnitTemplate { return pool[i%len(pool)] },
	})
}

// createRangedSquad mirrors initialplayersquads.go:createRangedSquad.
// Filters units by AttackRange >= 3, random selection, 3-5 units.
func createRangedSquad(manager *common.EntityManager, squadName string, worldPos coords.LogicalPosition) ecs.EntityID {
	pool := filterUnits(func(u unitdefs.UnitTemplate) bool { return u.Attributes.AttackRange >= 3 })
	if len(pool) == 0 {
		return createBalancedSquad(manager, squadName, worldPos)
	}
	count := common.GetRandomBetween(3, 5)
	return buildSquad(manager, squadName, worldPos, squadConfig{
		unitCount:  count,
		selectUnit: func(i int) unitdefs.UnitTemplate { return pool[common.RandomInt(len(pool))] },
	})
}

// createMagicSquad mirrors initialplayersquads.go:createMagicSquad.
// Filters units by AttackType == Magic, exactly 3 units.
func createMagicSquad(manager *common.EntityManager, squadName string, worldPos coords.LogicalPosition) ecs.EntityID {
	pool := filterUnits(func(u unitdefs.UnitTemplate) bool { return u.AttackType == unitdefs.AttackTypeMagic })
	if len(pool) == 0 {
		return createBalancedSquad(manager, squadName, worldPos)
	}
	return buildSquad(manager, squadName, worldPos, squadConfig{
		unitCount:  3,
		selectUnit: func(i int) unitdefs.UnitTemplate { return pool[common.RandomInt(len(pool))] },
	})
}

// createMixedSquad mirrors initialplayersquads.go:createMixedSquad.
// Alternates between ranged and magic units, 4-5 units.
func createMixedSquad(manager *common.EntityManager, squadName string, worldPos coords.LogicalPosition) ecs.EntityID {
	ranged := filterUnits(func(u unitdefs.UnitTemplate) bool { return u.Attributes.AttackRange >= 3 })
	magic := filterUnits(func(u unitdefs.UnitTemplate) bool { return u.AttackType == unitdefs.AttackTypeMagic })
	if len(ranged) == 0 || len(magic) == 0 {
		return createBalancedSquad(manager, squadName, worldPos)
	}
	count := common.GetRandomBetween(4, 5)
	return buildSquad(manager, squadName, worldPos, squadConfig{
		unitCount: count,
		selectUnit: func(i int) unitdefs.UnitTemplate {
			if i%2 == 0 {
				return ranged[common.RandomInt(len(ranged))]
			}
			return magic[common.RandomInt(len(magic))]
		},
	})
}

// createMeleeSquad creates an all-melee squad using MeleeRow attack type units.
func createMeleeSquad(manager *common.EntityManager, squadName string, worldPos coords.LogicalPosition) ecs.EntityID {
	pool := filterUnits(func(u unitdefs.UnitTemplate) bool { return u.AttackType == unitdefs.AttackTypeMeleeRow })
	if len(pool) == 0 {
		return createBalancedSquad(manager, squadName, worldPos)
	}
	count := 5
	if len(pool) < count {
		count = len(pool)
	}
	return buildSquad(manager, squadName, worldPos, squadConfig{
		unitCount:  count,
		selectUnit: func(i int) unitdefs.UnitTemplate { return pool[common.RandomInt(len(pool))] },
	})
}
