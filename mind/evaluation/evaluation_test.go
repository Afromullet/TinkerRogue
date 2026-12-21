package evaluation

import (
	"os"
	"testing"

	"game_main/tactical/squads/unitdefs"
	"game_main/templates"
	testfx "game_main/testing"
)

// TestMain loads powerconfig.json: the accessors read the validated config
// directly, with no code defaults behind it.
func TestMain(m *testing.M) {
	testfx.UseRealAssets()
	if err := templates.ReadPowerConfig(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// Every unit role has a multiplier, and it is the one in the data.
func TestGetRoleMultiplierFromConfig(t *testing.T) {
	configured := make(map[string]float64)
	for _, rm := range templates.PowerConfigTemplate.RoleMultipliers {
		configured[rm.Role] = rm.Multiplier
	}

	for _, role := range []unitdefs.UnitRole{unitdefs.RoleTank, unitdefs.RoleDPS, unitdefs.RoleSupport} {
		want, ok := configured[role.String()]
		if !ok {
			t.Errorf("powerconfig.json has no multiplier for %s", role)
			continue
		}
		if got := GetRoleMultiplierFromConfig(role); got != want || got <= 0 {
			t.Errorf("GetRoleMultiplierFromConfig(%s) = %v, want %v from the data", role, got, want)
		}
	}
}

func TestGetRoleMultiplierFromConfig_UnknownRole(t *testing.T) {
	// A value that is not a unit role is neutral
	if result := GetRoleMultiplierFromConfig(unitdefs.UnitRole(999)); result != 1.0 {
		t.Errorf("GetRoleMultiplierFromConfig(unknown) = %v, want 1.0", result)
	}
}

func TestGetCompositionBonusFromConfig(t *testing.T) {
	for _, cb := range templates.PowerConfigTemplate.CompositionBonuses {
		if got := GetCompositionBonusFromConfig(cb.UniqueTypes); got != cb.Bonus {
			t.Errorf("bonus for %d attack types = %v, want %v from the data", cb.UniqueTypes, got, cb.Bonus)
		}
	}
	// Counts the data does not cover (an empty squad, or all five attack types)
	for _, count := range []int{0, 5} {
		if got := GetCompositionBonusFromConfig(count); got != 1.0 {
			t.Errorf("bonus for %d attack types = %v, want 1.0", count, got)
		}
	}
}

// The one power profile comes from the data, with weights that sum to 1.
func TestGetPowerConfig_IsTheDefaultProfileFromTheData(t *testing.T) {
	cfg := GetPowerConfig()
	sum := cfg.OffensiveWeight + cfg.DefensiveWeight + cfg.UtilityWeight
	if sum < 0.99 || sum > 1.01 || cfg.HealthPenalty <= 0 {
		t.Fatalf("power config = %+v, want weights summing to 1 and a positive health penalty", *cfg)
	}
	for _, profile := range templates.PowerConfigTemplate.Profiles {
		if profile.Name == templates.DefaultPowerProfile && profile.OffensiveWeight != cfg.OffensiveWeight {
			t.Errorf("offensive weight = %v, want %v from the %q profile", cfg.OffensiveWeight, profile.OffensiveWeight, profile.Name)
		}
	}
}
