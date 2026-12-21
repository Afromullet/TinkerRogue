package guicombat

import (
	"fmt"

	"game_main/core/config"
	"game_main/gui/framework"
	"game_main/gui/guicombat/combatanimation"
	"game_main/gui/guicombat/combatbase"
	"game_main/gui/guicombat/combatvisualization"
	"game_main/gui/guisquads"
	"game_main/gui/widgets"
	"game_main/mind/combatlifecycle"
	"game_main/mind/encounter"
	"game_main/tactical/combat/battlelog"
	"game_main/tactical/combat/combatservices"
)

// CombatTurnFlow manages the turn lifecycle: ending turns, executing AI turns,
// chaining AI attack animations, and checking victory conditions.
type CombatTurnFlow struct {
	combatService *combatservices.CombatService
	visualization *combatvisualization.CombatVisualizationManager
	actionHandler *combatbase.CombatActionHandler
	queries       *framework.GUIQueries
	modeManager   *framework.UIModeManager
	panels        *framework.PanelRegistry
	context       *framework.UIContext
	encounter     encounter.EncounterController

	// combatOver is set by finishCombat once the simulation side of the battle has
	// been torn down, and cleared by beginCombat. While it is set the combat screen
	// is waiting for the queued transition and must not touch combat state.
	combatOver bool

	// UI components for refresh
	turnOrderComponent   *widgets.TextDisplayComponent
	factionInfoComponent *guisquads.DetailPanelComponent
	squadDetailComponent *guisquads.DetailPanelComponent
}

// NewCombatTurnFlow creates a new turn flow manager
func NewCombatTurnFlow(
	combatService *combatservices.CombatService,
	visualization *combatvisualization.CombatVisualizationManager,
	actionHandler *combatbase.CombatActionHandler,
	queries *framework.GUIQueries,
	modeManager *framework.UIModeManager,
	panels *framework.PanelRegistry,
	context *framework.UIContext,
	encounterController encounter.EncounterController,
) *CombatTurnFlow {
	return &CombatTurnFlow{
		combatService: combatService,
		visualization: visualization,
		actionHandler: actionHandler,
		queries:       queries,
		modeManager:   modeManager,
		panels:        panels,
		context:       context,
		encounter:     encounterController,
	}
}

// SetUIComponents sets the UI component references needed for refreshing panels
func (tf *CombatTurnFlow) SetUIComponents(
	turnOrder *widgets.TextDisplayComponent,
	factionInfo *guisquads.DetailPanelComponent,
	squadDetail *guisquads.DetailPanelComponent,
) {
	tf.turnOrderComponent = turnOrder
	tf.factionInfoComponent = factionInfo
	tf.squadDetailComponent = squadDetail
}

// HandleEndTurn ends the player's turn. The whole sequence (end turn, victory
// check, AI turns) runs headlessly in CombatService.EndTurn; this method only
// presents the result.
func (tf *CombatTurnFlow) HandleEndTurn() {
	if tf.combatOver {
		return
	}

	tf.actionHandler.ClearMoveHistory()

	report, err := tf.combatService.EndTurn()
	if err != nil {
		return
	}

	tf.context.ModeCoordinator.GetTacticalState().Reset()
	tf.squadDetailComponent.SetText("Select a squad\nto view details")

	tf.presentTurn(report)
}

// presentTurn replays the AI's attacks, if any, then shows the resulting state.
// Everything in the report has already happened in the simulation.
func (tf *CombatTurnFlow) presentTurn(report *combatservices.TurnReport) {
	attacks := report.Attacks()
	if len(attacks) == 0 {
		tf.showTurnResult(report, false)
		return
	}

	animMode, exists := tf.modeManager.GetMode(framework.ModeCombatAnimation)
	caMode, ok := animMode.(*combatanimation.CombatAnimationMode)
	if !exists || !ok {
		tf.showTurnResult(report, false)
		return
	}

	tf.playAttack(caMode, attacks, 0, func() { tf.showTurnResult(report, true) })
	tf.modeManager.RequestTransition(caMode, "AI Attack Animation")
}

// playAttack sets up the animation for attacks[index] and chains to the next one.
// onDone runs after the last animation completes.
func (tf *CombatTurnFlow) playAttack(caMode *combatanimation.CombatAnimationMode, attacks []combatservices.ExecutedAttack, index int, onDone func()) {
	attack := attacks[index]
	caMode.SetCombatants(attack.AttackerID, attack.DefenderID)
	caMode.SetAutoPlay(true)
	caMode.SetOnComplete(func() {
		caMode.ResetForNextAttack()
		if index+1 < len(attacks) {
			tf.playAttack(caMode, attacks, index+1, onDone)
			return
		}
		onDone()
	})
}

// showTurnResult finishes the battle if the report says it is over; otherwise it
// returns to the combat screen (when coming from the animation screen) and
// refreshes the turn panels.
func (tf *CombatTurnFlow) showTurnResult(report *combatservices.TurnReport, fromAnimation bool) {
	if report.Victory != nil {
		tf.finishCombat(report.Victory)
		return
	}

	if fromAnimation {
		tf.modeManager.RequestModeTransition(framework.ModeCombat, "AI attacks complete")
	}

	tf.turnOrderComponent.Refresh()
	tf.factionInfoComponent.ShowFaction(report.CurrentFaction)
}

// beginCombat marks a new battle as in progress. Called by CombatMode.Enter when a
// battle starts (not when returning from the attack animation).
func (tf *CombatTurnFlow) beginCombat() {
	tf.combatOver = false
}

// CombatOver reports whether finishCombat has run for the current battle.
func (tf *CombatTurnFlow) CombatOver() bool {
	return tf.combatOver
}

// finishCombat is the one place a battle ends. It runs the simulation-side exit
// (resolution, rewards, teardown, post-combat callback), exports the battle log,
// drops per-battle GUI state, and requests the transition to the post-combat mode.
//
// It is an explicit call rather than a side effect of CombatMode.Exit because the
// battle can be decided while the attack animation screen is current (the AI's
// last attack); CombatMode.Exit never runs on that path.
func (tf *CombatTurnFlow) finishCombat(result *combatservices.VictoryCheckResult) {
	if tf.combatOver {
		return
	}
	tf.combatOver = true

	// Read the destination before ExitCombat clears the active encounter.
	returnModeName := framework.ModeExploration
	if tf.encounter != nil {
		if mode := tf.encounter.PostCombatReturnMode(); mode != "" {
			returnModeName = framework.ModeName(mode) // the mind layer names the mode by its key
		}

		// Single call handles: resolution, rewards, entity cleanup, post-combat callback
		tf.encounter.ExitCombat(
			combatlifecycle.DetermineExitReason(result.IsPlayerVictory),
			&combatlifecycle.EncounterOutcome{IsPlayerVictory: result.IsPlayerVictory},
			tf.combatService)
	}

	tf.exportBattleLog(result)

	// TeardownCombat (run inside ExitCombat above) reset the AI-side threat maps;
	// drop the GUI-side evaluator cache too so it doesn't retain the disposed factions.
	tf.visualization.ResetThreatState()
	// CombatMode.Exit also clears these, but it does not run when the battle ends
	// on the attack animation screen.
	tf.visualization.ClearAllVisualizations()

	returnMode, exists := tf.modeManager.GetMode(returnModeName)
	if !exists {
		fmt.Printf("WARNING: post-combat mode %q is not registered; staying on the combat screen\n", returnModeName)
		return
	}
	tf.modeManager.RequestTransition(returnMode, "Combat ended - "+result.VictorName+" victorious")
}

// exportBattleLog writes the battle record if recording is enabled.
func (tf *CombatTurnFlow) exportBattleLog(result *combatservices.VictoryCheckResult) {
	recorder := tf.combatService.BattleRecorder
	if !config.ENABLE_COMBAT_LOG_EXPORT || recorder == nil || !recorder.IsEnabled() {
		return
	}
	record := recorder.Finalize(&battlelog.VictoryInfo{
		RoundsCompleted: result.RoundsCompleted,
		VictorFaction:   result.VictorFaction,
		VictorName:      result.VictorName,
	})
	if err := battlelog.ExportBattleJSON(record, config.COMBAT_LOG_EXPORT_DIR); err != nil {
		fmt.Printf("Error exporting battle log: %v\n", err)
	}
	recorder.Clear()
	recorder.SetEnabled(false)
}
