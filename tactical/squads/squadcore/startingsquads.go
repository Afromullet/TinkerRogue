package squadcore

import (
	"sort"

	"game_main/tactical/squads/unitdefs"
)

// StartingSquadRecipe describes one kind of starting squad: how many units and
// which pools they are drawn from. Unit i is drawn from Pools[i % len(Pools)], so
// a recipe with two pools alternates between them. Where units stand is decided
// by SquadLayout from each unit's role and footprint.
type StartingSquadRecipe struct {
	MinUnits, MaxUnits int
	Pools              []func() []unitdefs.UnitTemplate

	// InOrder takes units from the pool in order instead of at random (the
	// balanced squad: one of each of the first few unit types).
	InOrder bool
}

// StartingSquadBalanced is the recipe every other recipe falls back to when its
// own pool is empty.
const StartingSquadBalanced = "balanced"

func allUnits() []unitdefs.UnitTemplate    { return unitdefs.Units }
func rangedUnits() []unitdefs.UnitTemplate { return unitdefs.FilterByAttackRange(3) }
func magicUnits() []unitdefs.UnitTemplate {
	return unitdefs.FilterByAttackType(unitdefs.AttackTypeMagic)
}
func cavalryUnits() []unitdefs.UnitTemplate { return unitdefs.FilterByMinMovementSpeed(6) }

// StartingSquadRecipes maps a squad type ID to its recipe. This table is the
// definition of the squad types: initialsetup.json's typePool entries are
// checked against its keys at boot (setup/gamedata), so adding a type is one row.
var StartingSquadRecipes = map[string]StartingSquadRecipe{
	StartingSquadBalanced: {MinUnits: 5, MaxUnits: 5, Pools: []func() []unitdefs.UnitTemplate{allUnits}, InOrder: true},
	"ranged":              {MinUnits: 3, MaxUnits: 5, Pools: []func() []unitdefs.UnitTemplate{rangedUnits}},
	"magic":               {MinUnits: 3, MaxUnits: 3, Pools: []func() []unitdefs.UnitTemplate{magicUnits}},
	"mixed":               {MinUnits: 4, MaxUnits: 5, Pools: []func() []unitdefs.UnitTemplate{rangedUnits, magicUnits}},
	"cavalry":             {MinUnits: 4, MaxUnits: 5, Pools: []func() []unitdefs.UnitTemplate{cavalryUnits}},
}

// StartingSquadTypeIDs returns the known squad type IDs, sorted.
func StartingSquadTypeIDs() []string {
	ids := make([]string, 0, len(StartingSquadRecipes))
	for id := range StartingSquadRecipes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
