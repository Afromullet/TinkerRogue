package evaluation

import (
	"game_main/templates"
)

// PowerConfig holds configurable weights for power calculations.
// Used by both encounter generation and AI threat assessment for consistent evaluation.
// Pure data component - no logic.
//
// Only top-level category weights are configurable. Sub-calculations use fixed
// formulas internally (e.g., offensive = damage * hitRate * critMultiplier).
type PowerConfig struct {
	// Unit-level weights (0.0-1.0 range, sum should equal 1.0)
	OffensiveWeight float64 // Weight for offensive stats (damage output)
	DefensiveWeight float64 // Weight for defensive stats (survivability)
	UtilityWeight   float64 // Weight for utility (role, abilities, cover)

	// Squad-level modifiers
	HealthPenalty float64 // Exponent for health-based power scaling (e.g., 2.0 = squared)
}

// GetPowerConfig returns the weights used to score squad power: the default
// profile from powerconfig.json, which the loader guarantees exists
// (templates.DefaultPowerProfile). There is one profile and one accessor; if a
// second weighting is ever needed, add a typed name and an error on a miss
// rather than a string lookup with a silent fallback.
func GetPowerConfig() *PowerConfig {
	for _, profile := range templates.PowerConfigTemplate.Profiles {
		if profile.Name == templates.DefaultPowerProfile {
			return &PowerConfig{
				OffensiveWeight: profile.OffensiveWeight,
				DefensiveWeight: profile.DefensiveWeight,
				UtilityWeight:   profile.UtilityWeight,
				HealthPenalty:   profile.HealthPenalty,
			}
		}
	}
	// Only reachable when powerconfig.json has not been loaded.
	return &PowerConfig{}
}
