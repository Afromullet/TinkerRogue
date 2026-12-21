package evaluation

import (
	"game_main/tactical/squads/unitdefs"
	"game_main/templates"
)

// Scaling constants for power calculations.
// These are internal implementation details, not designer-tunable parameters.
// They convert raw stat values to comparable power scores.
const (
	RoleScalingFactor          = 10.0  // Base multiplier for role value
	CoverScalingFactor         = 100.0 // Scale cover value (0.0-0.5) to comparable range (0-50)
	CoverBeneficiaryMultiplier = 2.5   // Average units protected per cover provider
)

// --- Data-Driven Accessor Functions ---
// These functions retrieve role and scaling configuration from JSON templates.
// They replace direct map access to enable designer-friendly tuning.

// GetRoleMultiplierFromConfig returns the role multiplier from powerconfig.json.
// Every unit role has one (validated at load). A value that is not a unit role
// is neutral: 1.0.
func GetRoleMultiplierFromConfig(role unitdefs.UnitRole) float64 {
	roleStr := role.String()
	for _, rm := range templates.PowerConfigTemplate.RoleMultipliers {
		if rm.Role == roleStr {
			return rm.Multiplier
		}
	}
	return 1.0
}

// GetCompositionBonusFromConfig returns the composition bonus for a squad with
// the given number of distinct attack types. powerconfig.json defines it for 1
// to 4 types (validated at load); any other count gets no bonus or penalty.
func GetCompositionBonusFromConfig(uniqueAttackTypes int) float64 {
	for _, cb := range templates.PowerConfigTemplate.CompositionBonuses {
		if cb.UniqueTypes == uniqueAttackTypes {
			return cb.Bonus
		}
	}
	return 1.0
}
