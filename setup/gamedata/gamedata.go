// Package gamedata loads every static gamedata file the game needs, in one
// ordered pass with one failure policy: the first problem is returned as an
// error and the caller stops. It has no GUI dependencies, so the game, the
// combat simulator and tests all load the same data the same way.
package gamedata

import (
	"fmt"

	"game_main/campaign/overworld/core"
	"game_main/campaign/raid"
	"game_main/core/coords"
	"game_main/tactical/combat/combatmath"
	"game_main/tactical/powers/artifacts"
	"game_main/tactical/powers/perks"
	"game_main/tactical/squads/unitdefs"
	"game_main/templates"
	"game_main/world/garrisongen"
	"game_main/world/worldgen"
)

// loadSteps is every load and every cross-file check, in the order they must
// run. A step may rely on the steps above it. To add a gamedata file owned by a
// domain package: give that package a templates.Loader[T] with a validator and
// add its load function here.
var loadSteps = []struct {
	name string
	run  func() error
}{
	// The 15 files owned by templates (see templates.ReadGameData for their order)
	{"templates", templates.ReadGameData},
	// The coordinate manager is first built at package init; rebuild it from the
	// display section of gameconfig.json now that the file is in
	{"display", func() error { coords.ApplyDisplayConfig(); return nil }},
	// Unit templates are built from the monster data
	{"unit templates", unitdefs.InitUnitTemplatesFromJSON},

	{"perk definitions", perks.LoadPerkDefinitions},
	{"perk balance", perks.LoadPerkBalanceConfig},
	{"artifact balance", artifacts.LoadArtifactBalanceConfig},
	{"combat balance", combatmath.LoadCombatBalanceConfig},
	{"raid archetypes", raid.LoadArchetypeData},
	{"raid config", raid.LoadRaidConfig},
	{"map generation", worldgen.LoadConfig},
	{"garrison floors", garrisongen.LoadConfig},

	// Checks across files and between data and code
	{"perk behaviors", perks.ValidateHookCoverage},
	{"artifact behaviors", artifacts.ValidateBehaviorCoverage},
	{"names owned by other packages", validateOwnedNames},
	{"raid references", raid.ValidateRaidReferences},
	{"node registry", core.ValidateNodeRegistry},
}

// LoadGameData loads and validates all static game data. It returns the first
// error; the game's main function is the one place that exits on it.
func LoadGameData() error {
	for _, step := range loadSteps {
		if err := step.run(); err != nil {
			return fmt.Errorf("game data: %s: %w", step.name, err)
		}
	}
	return nil
}
