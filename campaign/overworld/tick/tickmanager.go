// Package tick orchestrates the overworld subsystems (influence, threat,
// faction, victory) once per turn. It breaks the circular dependency by
// importing both core and the subsystems.
package tick

import (
	"fmt"
	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/faction"
	"game_main/campaign/overworld/influence"
	"game_main/campaign/overworld/threat"
	"game_main/campaign/overworld/victory"
	"game_main/core/common"

	"github.com/bytearena/ecs"
)

// TickResult captures the outcome of a single tick advancement.
type TickResult struct {
	PendingRaid *core.PendingRaid // Non-nil if a faction raid targets a garrisoned player node

	// GameOver is set on the tick that ends the game (victory or defeat), with the
	// message for the player. core.VictoryNone otherwise.
	GameOver       core.VictoryCondition
	GameOverReason string
}

// CreateTickStateEntity creates the singleton tick state entity, and with it the
// victory state the tick checks every turn.
func CreateTickStateEntity(manager *common.EntityManager) ecs.EntityID {
	if victory.GetVictoryState(manager) == nil {
		victory.CreateVictoryStateEntity(manager)
	}

	entity := manager.World.NewEntity()
	entity.AddComponent(core.TickStateComponent, &core.TickStateData{
		CurrentTick: 0,
		IsGameOver:  false,
	})

	// Start recording session when tick state is created
	core.StartRecordingSession(0)

	return entity.GetID()
}

// AdvanceTick executes one turn of overworld simulation (turn-based system).
// This is the master orchestration function that updates all subsystems in sequence,
// then checks whether the game has been won or lost.
// Returns immediately if game is over (victory/defeat achieved).
// Returns TickResult containing any pending raid and, on the tick that ends the
// game, the outcome.
//
// This function should be called when the player performs actions that advance time:
//   - Manual advancement (Space key)
//   - Movement/travel
//   - Other turn-consuming actions
func AdvanceTick(manager *common.EntityManager) (TickResult, error) {
	result := TickResult{}

	tickState := core.GetTickState(manager)
	if tickState == nil {
		return result, fmt.Errorf("tick state not initialized")
	}

	if tickState.IsGameOver {
		return result, nil
	}

	// Increment tick counter
	tickState.CurrentTick++
	tick := tickState.CurrentTick

	// Resolve influence interactions before subsystems use the results
	influence.UpdateInfluenceInteractions(manager, tick)

	// Execute subsystems in order (world continues evolving during travel)
	threat.UpdateThreatNodes(manager, tick)
	result.PendingRaid = faction.UpdateFactions(manager, tick)

	// Events are logged inline by individual systems via LogEvent()

	// The world has moved; has the game been decided?
	if condition, reason := victory.CheckVictoryCondition(manager); condition != core.VictoryNone {
		endGame(tickState, condition, reason)
		result.GameOver, result.GameOverReason = condition, reason
		result.PendingRaid = nil // nothing more happens once the game is over
	}

	return result, nil
}

// endGame stops the simulation and closes the session recording. It is the one
// place the game ends.
func endGame(tickState *core.TickStateData, condition core.VictoryCondition, reason string) {
	tickState.IsGameOver = true

	eventType, outcome := core.EventVictory, "Victory"
	if condition == core.VictoryPlayerLoses {
		eventType, outcome = core.EventDefeat, "Defeat"
	}
	core.LogEvent(eventType, tickState.CurrentTick, 0, reason, nil)

	if err := core.FinalizeRecording(outcome, reason); err != nil {
		core.Warnf("Failed to export overworld log: %v", err)
	}
	core.ClearRecording()
}
