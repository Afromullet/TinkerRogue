package behavior

import (
	"game_main/tactical/squads/unitdefs"
	"game_main/templates"
)

// Every value in this file comes from aiconfig.json, which templates validates
// at load (validateAIConfig): each role has behavior weights, and the shared
// weights, the threat distances and the heal radius are positive. There are no
// code defaults behind them; tests load the real file in TestMain.

// getSharedRangedWeight returns the shared ranged threat weight from config,
// scaled by the active difficulty multiplier.
func getSharedRangedWeight() float64 {
	return templates.AIConfigTemplate.SharedRangedWeight * templates.GlobalDifficulty.AI().SharedRangedWeightScale
}

// getSharedPositionalWeight returns the shared positional awareness weight from config,
// scaled by the active difficulty multiplier.
func getSharedPositionalWeight() float64 {
	return templates.AIConfigTemplate.SharedPositionalWeight * templates.GlobalDifficulty.AI().SharedPositionalWeightScale
}

// RoleThreatWeights defines how each role weighs different threat layers.
// Negative weights = attraction (e.g., tanks seek melee danger, support seeks wounded allies)
// Positive weights = avoidance (e.g., support avoids all danger)
type RoleThreatWeights struct {
	MeleeWeight      float64
	RangedWeight     float64
	SupportWeight    float64
	PositionalWeight float64
}

// --- Data-Driven Accessor Functions ---
// These functions retrieve AI behavior configuration from JSON templates.
// They replace direct constant access to enable designer-friendly tuning.

// atLeastOne applies a difficulty offset to a configured distance without
// letting it drop below 1.
func atLeastOne(base, offset int) int {
	if base+offset < 1 {
		return 1
	}
	return base + offset
}

// GetFlankingThreatRangeBonus returns the flanking threat range bonus from config,
// adjusted by the active difficulty offset.
func GetFlankingThreatRangeBonus() int {
	return atLeastOne(templates.AIConfigTemplate.ThreatCalculation.FlankingThreatRangeBonus,
		templates.GlobalDifficulty.AI().FlankingRangeBonusOffset)
}

// GetIsolationThreshold returns the isolation distance threshold from config,
// adjusted by the active difficulty offset.
func GetIsolationThreshold() int {
	return atLeastOne(templates.AIConfigTemplate.ThreatCalculation.IsolationThreshold,
		templates.GlobalDifficulty.AI().IsolationThresholdOffset)
}

// GetRetreatSafeThreatThreshold returns the retreat safety threshold from config,
// adjusted by the active difficulty offset.
func GetRetreatSafeThreatThreshold() int {
	return atLeastOne(templates.AIConfigTemplate.ThreatCalculation.RetreatSafeThreatThreshold,
		templates.GlobalDifficulty.AI().RetreatSafeThresholdOffset)
}

// GetIsolationMaxDistance returns the distance at which isolation risk saturates to 1.0.
// No difficulty offset applies; it is a pure gradient parameter.
func GetIsolationMaxDistance() int {
	return templates.AIConfigTemplate.ThreatCalculation.IsolationMaxDistance
}

// GetEngagementPressureMax returns the combined melee+ranged threat that normalizes to 1.0.
// Combined threat above this value clamps every position to maximum engagement pressure, so
// raising it spreads the gradient out while lowering it saturates the layer sooner.
func GetEngagementPressureMax() int {
	return templates.AIConfigTemplate.ThreatCalculation.EngagementPressureMax
}

// GetRoleBehaviorWeights returns threat layer weights for a specific role from config.
// RangedWeight and PositionalWeight use shared config values (roles differentiated by
// melee/support). Every unit role has an entry (validated at load); a value that is not
// a unit role gets no melee or support weighting.
func GetRoleBehaviorWeights(role unitdefs.UnitRole) RoleThreatWeights {
	weights := RoleThreatWeights{
		RangedWeight:     getSharedRangedWeight(),
		PositionalWeight: getSharedPositionalWeight(),
	}
	roleStr := role.String()
	for _, rb := range templates.AIConfigTemplate.RoleBehaviors {
		if rb.Role == roleStr {
			weights.MeleeWeight = rb.MeleeWeight
			weights.SupportWeight = rb.SupportWeight
			break
		}
	}
	return weights
}

// GetSupportLayerParams returns support layer configuration parameters from config.
// Returns (healRadius, proximityRadius). proximityRadius is derived as healRadius - 1.
func GetSupportLayerParams() (healRadius, proximityRadius int) {
	healRadius = templates.AIConfigTemplate.SupportLayer.HealRadius
	return healRadius, healRadius - 1
}

// getPositionalRiskWeights returns the weights for combining the four positional
// risk dimensions (validated at load: none negative, at least one positive).
func getPositionalRiskWeights() templates.PositionalRiskWeightsConfig {
	return templates.AIConfigTemplate.PositionalRiskWeights
}
