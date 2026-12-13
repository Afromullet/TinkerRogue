package gamesetup

import (
	"fmt"
	"game_main/core/common"
	"game_main/tactical/powers/spells"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"
	"game_main/templates"

	"github.com/bytearena/ecs"
)

// startingLeaderLeadership is the Leadership given to a starting squad's leader.
const startingLeaderLeadership = 20

// squadRecipe describes one kind of starting squad: how many units and which
// pools they are drawn from. Unit i is drawn from pools[i % len(pools)], so a
// recipe with two pools alternates between them. Where units stand is decided by
// squadcore.SquadLayout from each unit's role and footprint.
type squadRecipe struct {
	minUnits, maxUnits int
	pools              []func() []unitdefs.UnitTemplate

	// inOrder takes units from the pool in order instead of at random (the
	// "balanced" squad: one of each of the first few unit types).
	inOrder bool
}

func allUnits() []unitdefs.UnitTemplate    { return unitdefs.Units }
func rangedUnits() []unitdefs.UnitTemplate { return unitdefs.FilterByAttackRange(3) }
func magicUnits() []unitdefs.UnitTemplate {
	return unitdefs.FilterByAttackType(unitdefs.AttackTypeMagic)
}
func cavalryUnits() []unitdefs.UnitTemplate { return unitdefs.FilterByMinMovementSpeed(6) }

// squadRecipes maps the JSON squad type ID to its recipe. Keep keys in sync
// with templates.validSquadTypeIDs.
var squadRecipes = map[string]squadRecipe{
	"balanced": {minUnits: 5, maxUnits: 5, pools: []func() []unitdefs.UnitTemplate{allUnits}, inOrder: true},
	"ranged":   {minUnits: 3, maxUnits: 5, pools: []func() []unitdefs.UnitTemplate{rangedUnits}},
	"magic":    {minUnits: 3, maxUnits: 3, pools: []func() []unitdefs.UnitTemplate{magicUnits}},
	"mixed":    {minUnits: 4, maxUnits: 5, pools: []func() []unitdefs.UnitTemplate{rangedUnits, magicUnits}},
	"cavalry":  {minUnits: 4, maxUnits: 5, pools: []func() []unitdefs.UnitTemplate{cavalryUnits}},
}

// createStartingSquad builds one starting squad of the given type. A random unit
// leads it. A recipe whose pool is empty (the data has no such units) falls back
// to the balanced recipe, except "balanced" itself, which is then an error.
func createStartingSquad(manager *common.EntityManager, typeID, squadName string) (ecs.EntityID, error) {
	recipe, ok := squadRecipes[typeID]
	if !ok {
		return 0, fmt.Errorf("unknown squad type %q (validation should have caught this)", typeID)
	}

	pools := make([][]unitdefs.UnitTemplate, len(recipe.pools))
	for i, pool := range recipe.pools {
		pools[i] = pool()
		if len(pools[i]) == 0 {
			if typeID == "balanced" {
				return 0, fmt.Errorf("no unit templates available")
			}
			return createStartingSquad(manager, "balanced", squadName)
		}
	}

	count := recipe.minUnits
	if recipe.maxUnits > recipe.minUnits {
		count = common.GetRandomBetween(recipe.minUnits, recipe.maxUnits)
	}

	layout := squadcore.NewSquadLayout()
	for i := 0; i < count; i++ {
		pool := pools[i%len(pools)]
		var unit unitdefs.UnitTemplate
		if recipe.inOrder {
			if i >= len(pool) {
				break
			}
			unit = pool[i]
		} else {
			unit = pool[common.RandomInt(len(pool))]
		}
		layout.Add(unit) // a unit with no room left is simply not added
	}
	if layout.Len() == 0 {
		return 0, fmt.Errorf("no units could be placed for a %s squad", typeID)
	}
	layout.SetLeader(common.RandomInt(layout.Len()), startingLeaderLeadership)

	return squadcore.CreateSquad(manager, squadcore.SquadSpec{
		Name:  squadName,
		Units: layout.Units(),
	}), nil
}

// CreateSquadsForCommander creates cfg.Count starting squads for the given roster
// owner, randomly picking each squad's type from cfg.TypePool. All squads start in
// reserves (IsDeployed = false). rosterOwnerID is the entity that holds the
// SquadRoster (commander or player). unitRosterOwnerID always holds the player's
// UnitRoster.
func CreateSquadsForCommander(rosterOwnerID, unitRosterOwnerID ecs.EntityID, manager *common.EntityManager, cfg templates.JSONSquadSetup) error {
	if cfg.Count <= 0 {
		return nil
	}
	if len(unitdefs.Units) == 0 {
		return fmt.Errorf("no unit templates available - call InitUnitTemplatesFromJSON() first")
	}

	roster := rstr.GetPlayerSquadRoster(rosterOwnerID, manager)
	if roster == nil {
		return fmt.Errorf("entity %d has no squad roster component", rosterOwnerID)
	}
	unitRoster := rstr.GetPlayerRoster(unitRosterOwnerID, manager)
	if unitRoster == nil {
		return fmt.Errorf("entity %d has no unit roster component", unitRosterOwnerID)
	}

	namePrefix := cfg.NamePrefix
	if namePrefix == "" {
		namePrefix = "Commander"
	}

	for i := 0; i < cfg.Count; i++ {
		typeID := cfg.TypePool[common.RandomInt(len(cfg.TypePool))]
		squadName := fmt.Sprintf("%s Squad %d", namePrefix, i+1)
		squadID, err := createStartingSquad(manager, typeID, squadName)
		if err != nil {
			return fmt.Errorf("failed to create %s: %w", squadName, err)
		}

		squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent)
		if squadData == nil {
			return fmt.Errorf("failed to get squad data for %s", squadName)
		}
		squadData.IsDeployed = false

		// Add to owner's squad roster FIRST so FindCommanderForSquad can resolve
		// the commander inside InitSquadSpellsFromLeader below.
		if err := roster.AddSquad(squadID); err != nil {
			return fmt.Errorf("failed to add %s to roster: %w", squadName, err)
		}

		// Attach spell capability now that the squad→commander link exists, so
		// spell filtering uses the commander's progression library.
		spells.InitSquadSpellsFromLeader(squadID, manager)

		if err := registerSquadUnitsInRoster(squadID, unitRoster, manager); err != nil {
			return fmt.Errorf("failed to register units for %s: %w", squadName, err)
		}
	}

	fmt.Printf("\n=== Initial Squads Created for %s ===\n", namePrefix)
	fmt.Printf("Total squads: %d\n", cfg.Count)
	for _, squadID := range roster.OwnedSquads {
		squadData := common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent)
		if squadData != nil {
			fmt.Printf("  - Squad '%s': IsDeployed=%v, Units=%d\n",
				squadData.Name,
				squadData.IsDeployed,
				len(squadcore.GetUnitIDsInSquad(squadID, manager)))
		}
	}
	fmt.Printf("=====================================\n\n")

	return nil
}

// CreateInitialRosterUnits creates standalone units (not in any squad) and adds
// them to the player's UnitRoster. Count is read from initialsetup.json.
func CreateInitialRosterUnits(unitRosterOwnerID ecs.EntityID, manager *common.EntityManager) error {
	count := templates.InitialSetupTemplate.RosterUnits.Count
	if count <= 0 {
		return nil
	}
	if len(unitdefs.Units) == 0 {
		return fmt.Errorf("no unit templates available - call InitUnitTemplatesFromJSON() first")
	}

	roster := rstr.GetPlayerRoster(unitRosterOwnerID, manager)
	if roster == nil {
		return fmt.Errorf("entity %d has no unit roster component", unitRosterOwnerID)
	}

	for i := 0; i < count; i++ {
		template := unitdefs.Units[common.RandomInt(len(unitdefs.Units))]
		unitEntity, err := squadcore.CreateUnitEntity(manager, template)
		if err != nil {
			return fmt.Errorf("failed to create roster unit %d: %w", i, err)
		}
		unitID := unitEntity.GetID()
		if err := roster.AddUnit(unitID); err != nil {
			return fmt.Errorf("failed to add unit %d to roster: %w", unitID, err)
		}
	}

	fmt.Printf("Created %d initial roster units for player (entity %d)\n", count, unitRosterOwnerID)
	return nil
}

func registerSquadUnitsInRoster(squadID ecs.EntityID, roster *rstr.UnitRoster, manager *common.EntityManager) error {
	return rstr.RegisterSquadUnitsInRoster(roster, squadID, manager)
}
