package combatlifecycle

import (
	"game_main/core/common"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// CombatTeardown handles tactical-side entity disposal when exiting combat.
// Implemented by CombatService (satisfies via Go structural typing, no import needed).
// The implementation strips combat-only components from player squads internally
// (faction membership, perk round state, positions, IsDeployed) — the caller
// does not need to follow up.
// Invoked by EncounterService.ExitCombat as one step in the exit orchestration —
// it is NOT the full combat-exit flow.
type CombatTeardown interface {
	TeardownCombat(enemySquadIDs []ecs.EntityID)
}

// ApplyHPRecovery restores a percentage of max HP to all living units in a squad.
func ApplyHPRecovery(manager *common.EntityManager, squadID ecs.EntityID, hpPercent int) {
	for _, unitID := range squadcore.GetUnitIDsInSquad(squadID, manager) {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, unitID, common.AttributeComponent)
		if attr != nil && attr.CurrentHealth > 0 {
			heal := attr.GetMaxHealth() * hpPercent / 100
			attr.CurrentHealth += heal
			if attr.CurrentHealth > attr.GetMaxHealth() {
				attr.CurrentHealth = attr.GetMaxHealth()
			}
		}
	}
}
