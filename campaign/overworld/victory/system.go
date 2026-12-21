// Package victory decides whether the overworld game has been won or lost.
//
// The game is lost when threats overwhelm the map (two thresholds in
// overworldconfig.json, victoryConditions) and won when every threat has been
// eliminated. tick.AdvanceTick runs the check once per tick and ends the game
// on a result; nothing else writes the outcome.
package victory

import (
	"fmt"

	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/threat"
	"game_main/core/common"
	"game_main/templates"

	"github.com/bytearena/ecs"
)

// CreateVictoryStateEntity creates the singleton that records the game's outcome.
func CreateVictoryStateEntity(manager *common.EntityManager) ecs.EntityID {
	entity := manager.World.NewEntity()
	entity.AddComponent(core.VictoryStateComponent, &core.VictoryStateData{})
	return entity.GetID()
}

// CheckVictoryCondition evaluates whether the player has won or lost and records
// a result in the victory state. Returns the condition and a message for the
// player; core.VictoryNone while the game is in progress (or when there is no
// victory state). Once decided, the same result is returned on every call.
//
// It only decides. Ending the game (stopping the tick, logging, exporting the
// session) is the caller's job: see tick.AdvanceTick.
func CheckVictoryCondition(manager *common.EntityManager) (core.VictoryCondition, string) {
	state := GetVictoryState(manager)
	if state == nil {
		return core.VictoryNone, ""
	}
	if state.Condition != core.VictoryNone {
		return state.Condition, state.Reason
	}

	threatCount := threat.CountThreatNodes(manager)
	if threatCount > 0 {
		state.ThreatsSeen = true
	}

	// Defeat is checked first
	if defeated, reason := CheckPlayerDefeat(manager); defeated {
		state.Condition, state.Reason = core.VictoryPlayerLoses, reason
		return state.Condition, state.Reason
	}

	// Winning needs threats to have existed: a map on which none has spawned yet
	// is not a victory.
	if state.ThreatsSeen && threatCount == 0 {
		state.Condition, state.Reason = core.VictoryPlayerWins, "Victory! All threats eliminated"
		return state.Condition, state.Reason
	}

	return core.VictoryNone, ""
}

// CheckPlayerDefeat checks if player has lost.
// Returns (isDefeated, defeatMessage). Empty message means not defeated.
func CheckPlayerDefeat(manager *common.EntityManager) (bool, string) {
	conditions := templates.OverworldConfigTemplate.VictoryConditions

	// Check threat influence
	totalInfluence := GetTotalThreatInfluence(manager)
	if totalInfluence > conditions.MaxThreatInfluence {
		return true, fmt.Sprintf("Defeat! Overwhelmed by threat influence (%.1f)", totalInfluence)
	}

	// Check high-intensity threats
	highCount := threat.CountHighIntensityThreats(manager, conditions.HighIntensityThreshold)
	if highCount >= conditions.MaxHighIntensityThreats {
		return true, fmt.Sprintf("Defeat! Too many powerful threats (%d tier-%d+ threats)",
			highCount, conditions.HighIntensityThreshold)
	}

	return false, ""
}

// GetTotalThreatInfluence calculates combined threat pressure as sum of intensities.
// Uses unified OverworldNodeComponent, filters by threat category.
func GetTotalThreatInfluence(manager *common.EntityManager) float64 {
	total := 0.0

	for _, result := range core.OverworldNodeView.Get() {
		nodeData := common.GetComponentType[*core.OverworldNodeData](result.Entity, core.OverworldNodeComponent)
		if nodeData != nil && nodeData.Category == core.NodeCategoryThreat {
			total += float64(nodeData.Intensity)
		}
	}

	return total
}

// GetVictoryState retrieves singleton victory state
func GetVictoryState(manager *common.EntityManager) *core.VictoryStateData {
	for _, result := range manager.World.Query(core.VictoryStateTag) {
		return common.GetComponentType[*core.VictoryStateData](result.Entity, core.VictoryStateComponent)
	}
	return nil
}
