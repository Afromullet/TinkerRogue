package simulator

import (
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/mind/ai"
	"game_main/tactical/combat/battlelog"
	"game_main/tactical/combat/combatservices"

	"github.com/bytearena/ecs"
)

// maxRounds bounds a battle that never resolves (for example two squads that
// cannot damage each other). Counted in combat rounds, as the turn manager counts them.
const maxRounds = 100

// RunBattle executes a full combat simulation between two sides and returns the
// completed BattleRecord for export.
//
// Both sides are AI-controlled and the battle runs on the game's own code paths:
// the real AI (mind/ai) decides every action, and CombatService.EndTurn sequences
// the turns exactly as it does for the combat screen. Anything measured here is
// therefore a measurement of the game, not of a simulator-only rule set.
func RunBattle(manager *common.EntityManager, sideASquadIDs, sideBSquadIDs []ecs.EntityID) *battlelog.BattleRecord {
	// 1. Create CombatService with the AI wired in, as setup/gamesetup does
	combatService := combatservices.NewCombatService(manager)
	aiSetup := ai.SetupCombatAI(
		manager, combatService.TurnManager, combatService.MovementSystem,
		combatService.CombatActSystem, combatService.CombatCache,
	)
	combatService.AI.Install(aiSetup.Controller, aiSetup.ThreatProvider, aiSetup.EvalFactory)

	// 2. Create factions (both AI-controlled)
	factionA := combatService.FactionManager.CreateCombatFaction("Side A", false)
	factionB := combatService.FactionManager.CreateCombatFaction("Side B", false)

	// 3. Assign squads to factions
	posA := coords.LogicalPosition{X: 10, Y: 10}
	posB := coords.LogicalPosition{X: 11, Y: 10}

	for _, id := range sideASquadIDs {
		if err := combatService.FactionManager.AddSquadToFaction(factionA, id, posA); err != nil {
			fmt.Printf("  WARNING: Failed to add squad %d to Side A: %v\n", id, err)
		}
	}
	for _, id := range sideBSquadIDs {
		if err := combatService.FactionManager.AddSquadToFaction(factionB, id, posB); err != nil {
			fmt.Printf("  WARNING: Failed to add squad %d to Side B: %v\n", id, err)
		}
	}

	// 4. Initialize combat (creates turn order, action states)
	factionIDs := []ecs.EntityID{factionA, factionB}
	if err := combatService.InitializeCombat(factionIDs); err != nil {
		fmt.Printf("  ERROR: Failed to initialize combat: %v\n", err)
		return nil
	}

	// 5. Enable battle recorder
	combatService.BattleRecorder.SetEnabled(true)
	combatService.BattleRecorder.Start()
	combatService.BattleRecorder.SetCurrentRound(combatService.TurnManager.GetCurrentRound())

	// 6. Combat loop. The faction that is first in the turn order plays before any
	// EndTurn; after that each EndTurn call ends a turn and plays the AI factions
	// that follow, returning once per round or when the battle is decided.
	combatService.PlayAITurn()

	var victory *combatservices.VictoryCheckResult
	for combatService.TurnManager.GetCurrentRound() <= maxRounds {
		report, err := combatService.EndTurn()
		if err != nil {
			fmt.Printf("  WARNING: EndTurn error: %v\n", err)
			break
		}
		if report.Victory != nil {
			victory = report.Victory
			break
		}
	}

	// 7. Finalize and return battle record
	if victory == nil {
		victory = combatService.CheckVictoryCondition()
	}

	victorInfo := &battlelog.VictoryInfo{
		RoundsCompleted: victory.RoundsCompleted,
		VictorFaction:   victory.VictorFaction,
		VictorName:      victory.VictorName,
	}

	record := combatService.BattleRecorder.Finalize(victorInfo)
	return record
}
