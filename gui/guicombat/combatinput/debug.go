package combatinput

import (
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// EnterDebugKillMode activates click-to-kill mode for debug purposes.
func (cih *CombatInputHandler) EnterDebugKillMode() {
	cih.inDebugKillMode = true
}

func (cih *CombatInputHandler) handleDebugKillClick(mouseX, mouseY int) {
	if cih.playerPos == nil {
		return
	}

	clickedPos := coords.MouseToLogicalPosition(mouseX, mouseY, *cih.playerPos)
	clickedSquadID := combatstate.GetSquadAtPosition(clickedPos, cih.deps.Queries.ECSManager)

	if clickedSquadID == 0 {
		return
	}

	cih.actionHandler.DebugKillSquad(clickedSquadID)
}

func (cih *CombatInputHandler) killAllEnemySquads() {
	encounterID := cih.deps.Encounter.GetCurrentEncounterID()
	if encounterID == 0 {
		return
	}

	playerFactionID := cih.deps.Queries.GetPlayerFactionForEncounter(encounterID)
	if playerFactionID == 0 {
		return
	}

	enemySquads := cih.deps.Queries.GetEnemySquadsForEncounter(playerFactionID, encounterID)

	if len(enemySquads) == 0 {
		return
	}

	for _, squadID := range enemySquads {
		cih.killAllUnitsInSquad(squadID)
	}

}

func (cih *CombatInputHandler) killAllUnitsInSquad(squadID ecs.EntityID) int {
	unitIDs := squadcore.GetUnitIDsInSquad(squadID, cih.deps.Queries.ECSManager)
	killed := 0

	for _, unitID := range unitIDs {
		unitEntity := cih.deps.Queries.ECSManager.FindEntityByID(unitID)
		if unitEntity == nil {
			continue
		}

		attr := common.GetComponentType[*common.Attributes](unitEntity, common.AttributeComponent)
		if attr != nil {
			attr.CurrentHealth = 0
			killed++
		}
	}

	return killed
}
