package gamedata

import (
	"os"
	"strings"
	"testing"

	"game_main/campaign/raid"
	"game_main/tactical/combat/combatmath"
	"game_main/tactical/powers/perks"
	"game_main/tactical/squads/unitdefs"
	"game_main/templates"
	testfx "game_main/testing"
)

func TestMain(m *testing.M) {
	testfx.UseRealAssets()
	os.Exit(m.Run())
}

// The shipped data must load cleanly through the one load path the game, the
// simulator and the tools use. This is the test that fails when a gamedata file
// is edited into a state the game would refuse to start with.
func TestLoadGameData_ShippedDataIsValid(t *testing.T) {
	if err := LoadGameData(); err != nil {
		t.Fatalf("LoadGameData: %v", err)
	}

	// Each domain-owned file actually arrived where its readers look.
	if len(unitdefs.Units) == 0 {
		t.Error("no unit templates after load")
	}
	if len(perks.PerkRegistry) == 0 {
		t.Error("no perk definitions after load")
	}
	if combatmath.CombatBalance.Counterattack.DamageMultiplier <= 0 {
		t.Error("combat balance not loaded: counterattacks would deal no damage")
	}
	if raid.RaidConfig == nil || len(raid.GarrisonArchetypes) == 0 {
		t.Error("raid config or archetypes not loaded")
	}
}

// Loading twice must give the same registries, not duplicates or errors: the
// simulator and tests call it more than once per process.
func TestLoadGameData_IsRepeatable(t *testing.T) {
	if err := LoadGameData(); err != nil {
		t.Fatalf("first load: %v", err)
	}
	units, perkCount := len(unitdefs.Units), len(perks.PerkRegistry)
	if err := LoadGameData(); err != nil {
		t.Fatalf("second load: %v", err)
	}
	if len(unitdefs.Units) != units || len(perks.PerkRegistry) != perkCount {
		t.Errorf("second load changed counts: units %d -> %d, perks %d -> %d",
			units, len(unitdefs.Units), perkCount, len(perks.PerkRegistry))
	}
}

// Names whose meaning belongs to another package are checked by asking that
// package. Each case plants one bad name in the loaded data.
func TestValidateOwnedNames_RejectsUnknownNames(t *testing.T) {
	if err := LoadGameData(); err != nil {
		t.Fatalf("LoadGameData: %v", err)
	}
	defer func() {
		if err := LoadGameData(); err != nil { // put the real data back
			t.Fatalf("reload: %v", err)
		}
	}()

	expectError := func(name, fragment string) {
		t.Helper()
		err := validateOwnedNames()
		if err == nil {
			t.Errorf("%s: accepted, want an error mentioning %q", name, fragment)
		} else if !strings.Contains(err.Error(), fragment) {
			t.Errorf("%s: error %q does not mention %q", name, err, fragment)
		}
	}

	// A stat name with a typo in a spell
	templates.SpellRegistry["test_bad_stat"] = &templates.SpellDefinition{
		ID: "test_bad_stat", StatModifiers: []templates.SpellStatModifier{{Stat: "strenght", Modifier: 1}},
	}
	expectError("stat typo", `unrecognized stat type "strenght"`)
	delete(templates.SpellRegistry, "test_bad_stat")

	// An area shape the game cannot draw
	templates.SpellRegistry["test_bad_shape"] = &templates.SpellDefinition{
		ID: "test_bad_shape", TargetType: templates.TargetAoETile, Shape: &templates.JSONTargetArea{Type: "Hexagon", Size: 2},
	}
	expectError("unknown shape", `unknown shape type "Hexagon"`)
	delete(templates.SpellRegistry, "test_bad_shape")

	// A starting perk that does not exist
	savedPerks := templates.GameConfig.Commander.StartingPerks
	templates.GameConfig.Commander.StartingPerks = []string{"brace_for_impakt"}
	expectError("unknown perk", `unknown perk "brace_for_impakt"`)
	templates.GameConfig.Commander.StartingPerks = savedPerks

	// A squad type and a faction type nobody defines
	templates.InitialSetupTemplate.Commanders[0].Squads.TypePool = []string{"siege"}
	expectError("unknown squad type", `unknown squad type "siege"`)
	templates.InitialSetupTemplate.Factions.Entries[0].Type = "pirates"
	expectError("unknown faction type", `unknown faction type "pirates"`)
}
