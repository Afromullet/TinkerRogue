package combatservices

import (
	"game_main/core/coords"

	"github.com/bytearena/ecs"
)

// ExecutedAttack is an attack that has already been resolved. Reported so a
// presentation layer can replay it.
type ExecutedAttack struct {
	AttackerID ecs.EntityID
	DefenderID ecs.EntityID
}

// AITurnController handles AI decision-making for a faction turn. Implemented by
// mind/ai; defined here so CombatService can drive the AI without importing it.
type AITurnController interface {
	// DecideFactionTurn plays the faction's whole turn and returns the attacks it
	// executed, in order. The controller keeps no record of them afterwards.
	DecideFactionTurn(factionID ecs.EntityID) []ExecutedAttack
	// Reset drops per-combat threat evaluator state at teardown.
	Reset()
}

// ThreatProvider provides faction-level threat data (base threat values per squad).
// Implemented by behavior.FactionThreatLevelManager; defined here so tactical/gui
// layers can use threat data without importing mind/behavior.
type ThreatProvider interface {
	// UpdateAllFactions recomputes threat for every faction currently in combat.
	// The provider finds the factions itself; nothing has to register them.
	UpdateAllFactions()
	GetSquadThreatAtRange(factionID, squadID ecs.EntityID, distance int) (float64, bool)
	// Reset drops all tracked faction threat state at combat teardown.
	Reset()
}

// ThreatSnapshot holds all threat layer values at a single map position.
// Returned by ThreatLayerEvaluator.EvaluateAt so callers get all values in one call.
type ThreatSnapshot struct {
	MeleeThreat        float64
	RangedPressure     float64
	SupportValue       float64
	FlankingRisk       float64
	IsolationRisk      float64
	EngagementPressure float64
	RetreatQuality     float64
}

// ThreatLayerEvaluator evaluates composite threat layers at map positions.
// Implemented by behavior.CompositeThreatEvaluator; defined here so tactical/gui
// layers can query threat layers without importing mind/behavior.
type ThreatLayerEvaluator interface {
	Update()
	EvaluateAt(pos coords.LogicalPosition) ThreatSnapshot
}
