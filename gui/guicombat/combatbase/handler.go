package combatbase

import (
	"errors"
	"game_main/gui/framework"

	"game_main/core/coords"
	"game_main/gui/guicombat/combatanimation"
	"game_main/tactical/combat/combatdisposal"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/squads/squadcommands"

	"github.com/bytearena/ecs"
)

// CombatActionHandler manages combat actions and their execution
type CombatActionHandler struct {
	deps            *CombatModeDeps
	commandExecutor *squadcommands.CommandExecutor
}

// NewCombatActionHandler creates a new combat action handler
func NewCombatActionHandler(deps *CombatModeDeps) *CombatActionHandler {
	return &CombatActionHandler{
		deps:            deps,
		commandExecutor: squadcommands.NewCommandExecutor(),
	}
}

func (cah *CombatActionHandler) SelectSquad(squadID ecs.EntityID) {
	cah.deps.BattleState.SelectedSquadID = squadID
}

func (cah *CombatActionHandler) ToggleInspectMode() {
	if cah.deps.BattleState.InInputMode(framework.CombatInputInspect) {
		cah.deps.BattleState.LeaveInputMode(framework.CombatInputInspect)
	} else {
		cah.deps.BattleState.EnterInputMode(framework.CombatInputInspect)
	}
}

func (cah *CombatActionHandler) ExitInspectMode() {
	cah.deps.BattleState.LeaveInputMode(framework.CombatInputInspect)
}

func (cah *CombatActionHandler) ToggleMoveMode() {
	if cah.deps.BattleState.SelectedSquadID == 0 {
		return
	}

	newMoveMode := !cah.deps.BattleState.InInputMode(framework.CombatInputMove)

	if newMoveMode {
		validTiles := cah.deps.CombatService.MovementSystem.GetValidMovementTiles(cah.deps.BattleState.SelectedSquadID)
		if len(validTiles) == 0 {
			return
		}
		cah.deps.BattleState.EnterInputMode(framework.CombatInputMove)
	} else {
		cah.deps.BattleState.LeaveInputMode(framework.CombatInputMove)
	}
}

func (cah *CombatActionHandler) SelectTarget(targetSquadID ecs.EntityID) {
	cah.deps.BattleState.SelectedTargetID = targetSquadID
	cah.ExecuteAttack()
}

func (cah *CombatActionHandler) ExecuteAttack() {
	selectedSquad := cah.deps.BattleState.SelectedSquadID
	selectedTarget := cah.deps.BattleState.SelectedTargetID

	if selectedSquad == 0 || selectedTarget == 0 {
		return
	}

	result := cah.deps.CombatService.CombatActSystem.ExecuteAttackAction(selectedSquad, selectedTarget)

	if !result.Status.Success {
		return
	}

	cah.ClearMoveHistory()

	if cah.deps.ModeManager != nil {
		if animMode, exists := cah.deps.ModeManager.GetMode(framework.ModeCombatAnimation); exists {
			if caMode, ok := animMode.(*combatanimation.CombatAnimationMode); ok {
				caMode.SetCombatants(selectedSquad, selectedTarget)
				caMode.SetOnComplete(func() {
					// Animation complete - no-op (results already applied)
				})
				cah.deps.ModeManager.RequestTransition(animMode, "Combat animation")
				return
			}
		}
	}
}

func (cah *CombatActionHandler) MoveSquad(squadID ecs.EntityID, newPos coords.LogicalPosition) error {
	movementSystem := cah.deps.CombatService.MovementSystem

	cmd := squadcommands.NewMoveSquadCommand(
		cah.deps.Queries.ECSManager,
		movementSystem,
		squadID,
		newPos,
	)

	result := cah.commandExecutor.Execute(cmd)
	if !result.Success {
		return errors.New(result.Error)
	}

	cah.deps.BattleState.LeaveInputMode(framework.CombatInputMove)
	return nil
}

func (cah *CombatActionHandler) UndoLastMove() {
	if !cah.CanUndoMove() {
		return
	}
	cah.commandExecutor.Undo()
}

func (cah *CombatActionHandler) CanUndoMove() bool {
	return cah.commandExecutor.CanUndo() && !cah.isSelectedSquadActed()
}

func (cah *CombatActionHandler) isSelectedSquadActed() bool {
	selectedSquadID := cah.deps.BattleState.SelectedSquadID
	if selectedSquadID == 0 {
		return false
	}
	actionState := combatstate.GetActionState(selectedSquadID, cah.deps.Queries.ECSManager)
	return actionState != nil && actionState.HasActed
}

func (cah *CombatActionHandler) ClearMoveHistory() {
	cah.commandExecutor.ClearHistory()
}

func (cah *CombatActionHandler) CycleSquadSelection() {
	currentFactionID := cah.deps.CombatService.TurnManager.GetCurrentFaction()
	factionData := cah.deps.Queries.GetFactionData(currentFactionID)
	if currentFactionID == 0 || factionData == nil || !factionData.IsPlayerControlled {
		return
	}

	aliveSquads := cah.deps.CombatService.GetAliveSquadsInFaction(currentFactionID)
	if len(aliveSquads) == 0 {
		return
	}

	currentIndex := -1
	selectedSquad := cah.deps.BattleState.SelectedSquadID
	for i, squadID := range aliveSquads {
		if squadID == selectedSquad {
			currentIndex = i
			break
		}
	}

	nextIndex := (currentIndex + 1) % len(aliveSquads)
	cah.SelectSquad(aliveSquads[nextIndex])
}

func (cah *CombatActionHandler) DebugKillSquad(squadID ecs.EntityID) {
	if cah.deps.BattleState.SelectedSquadID == squadID {
		cah.deps.BattleState.SelectedSquadID = 0
	}

	_ = combatdisposal.RemoveSquadFromMap(squadID, cah.deps.Queries.ECSManager)
}
