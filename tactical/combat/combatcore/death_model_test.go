package combatcore

// Tests for the pending-HP model: during an exchange a unit's death is decided in
// exactly one place (settleDamage), from its current HP minus all damage recorded
// so far, and healing is applied afterwards to survivors only.

import (
	"testing"

	"game_main/core/common"
	"game_main/tactical/combat/combatmath"
	"game_main/tactical/combat/combattypes"
	"game_main/tactical/squads/unitdefs"

	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// recordingDispatcher is a no-op dispatcher that records the death-prevention and
// post-damage calls, and can be scripted to prevent deaths or redirect damage.
type recordingDispatcher struct {
	combattypes.NoopPerkDispatcher

	preventDeaths    int // how many deaths DeathOverride will prevent
	overrideCalls    []ecs.EntityID
	redirectTo       ecs.EntityID
	redirectFraction int // percent of damage moved to redirectTo
	killFlags        []bool
}

func (d *recordingDispatcher) DeathOverride(unitID, squadID ecs.EntityID, manager *common.EntityManager) bool {
	d.overrideCalls = append(d.overrideCalls, unitID)
	if d.preventDeaths > 0 {
		d.preventDeaths--
		return true
	}
	return false
}

func (d *recordingDispatcher) DamageRedirect(defenderID, defenderSquadID ecs.EntityID, damage int, manager *common.EntityManager) (int, ecs.EntityID, int) {
	if d.redirectTo == 0 || defenderID == d.redirectTo {
		return damage, 0, 0
	}
	moved := damage * d.redirectFraction / 100
	return damage - moved, d.redirectTo, moved
}

func (d *recordingDispatcher) AttackerPostDamage(attackerID, defenderID, attackerSquadID, defenderSquadID ecs.EntityID, damage int, wasKill bool, manager *common.EntityManager) {
	d.killFlags = append(d.killFlags, wasKill)
}

func newResult() *combattypes.CombatResult {
	return &combattypes.CombatResult{Damage: combattypes.NewDamageRecord()}
}

func hp(manager *common.EntityManager, unitID ecs.EntityID) int {
	return common.GetComponentTypeByID[*common.Attributes](manager, unitID, common.AttributeComponent).CurrentHealth
}

// Bug C2: two hits of 6 on a 10 HP unit kill it, and the second hit is the kill.
func TestSettleDamage_AccumulatedHitsKillOnce(t *testing.T) {
	manager := setupCombatTestManager(t)
	squadID := createTestSquad(manager, "Defenders")
	unit := createTestUnit(manager, squadID, 0, 0, 10, 10, 0).GetID()
	dispatcher := &recordingDispatcher{}
	result := newResult()

	before, after, killed := settleDamage(dispatcher, unit, squadID, 6, result, manager)
	if before != 10 || after != 4 || killed {
		t.Errorf("first hit: before=%d after=%d killed=%v, want 10, 4, false", before, after, killed)
	}

	before, after, killed = settleDamage(dispatcher, unit, squadID, 6, result, manager)
	if before != 4 || after != 0 || !killed {
		t.Errorf("second hit: before=%d after=%d killed=%v, want 4, 0, true", before, after, killed)
	}

	if len(result.Damage.UnitsKilled) != 1 || result.Damage.UnitsKilled[0] != unit {
		t.Errorf("UnitsKilled = %v, want [%d]", result.Damage.UnitsKilled, unit)
	}
	if squadcore.WouldSquadSurvive(squadID, result.Damage.DamageByUnit, manager) {
		t.Error("WouldSquadSurvive disagrees with the kill")
	}
	if len(dispatcher.overrideCalls) != 1 {
		t.Errorf("death prevention asked %d times, want once (on the killing hit)", len(dispatcher.overrideCalls))
	}
}

// Bug C3: once a unit is lethally hit, later hits in the same exchange do not kill it again.
func TestSettleDamage_LaterHitsOnADeadUnitAreNotKills(t *testing.T) {
	manager := setupCombatTestManager(t)
	squadID := createTestSquad(manager, "Defenders")
	unit := createTestUnit(manager, squadID, 0, 0, 10, 10, 0).GetID()
	dispatcher := &recordingDispatcher{}
	result := newResult()

	if _, _, killed := settleDamage(dispatcher, unit, squadID, 15, result, manager); !killed {
		t.Fatal("lethal hit did not kill")
	}
	for i := 0; i < 2; i++ {
		before, after, killed := settleDamage(dispatcher, unit, squadID, 15, result, manager)
		if killed || before != 0 || after != 0 {
			t.Errorf("hit %d on a dead unit: before=%d after=%d killed=%v, want 0, 0, false", i+2, before, after, killed)
		}
	}

	if len(result.Damage.UnitsKilled) != 1 {
		t.Errorf("UnitsKilled = %v, want one entry", result.Damage.UnitsKilled)
	}
	if len(dispatcher.overrideCalls) != 1 {
		t.Errorf("death prevention asked %d times, want once", len(dispatcher.overrideCalls))
	}
}

func TestSettleDamage_PreventedDeathLeavesOneHP(t *testing.T) {
	manager := setupCombatTestManager(t)
	squadID := createTestSquad(manager, "Defenders")
	unit := createTestUnit(manager, squadID, 0, 0, 10, 10, 0).GetID()
	dispatcher := &recordingDispatcher{preventDeaths: 1}
	result := newResult()

	// A non-lethal hit does not ask.
	settleDamage(dispatcher, unit, squadID, 3, result, manager)
	if len(dispatcher.overrideCalls) != 0 {
		t.Fatal("death prevention was asked about a non-lethal hit")
	}

	before, after, killed := settleDamage(dispatcher, unit, squadID, 50, result, manager)
	if before != 7 || after != 1 || killed {
		t.Errorf("prevented death: before=%d after=%d killed=%v, want 7, 1, false", before, after, killed)
	}
	if got := result.Damage.DamageByUnit[unit]; got != 9 {
		t.Errorf("recorded damage = %d, want 9 (leaves 1 HP)", got)
	}
	if len(result.Damage.UnitsKilled) != 0 {
		t.Errorf("UnitsKilled = %v, want none", result.Damage.UnitsKilled)
	}

	// The prevention is spent; the next hit kills.
	if _, _, killed := settleDamage(dispatcher, unit, squadID, 1, result, manager); !killed {
		t.Error("hit after the prevention was spent did not kill")
	}

	combatmath.ApplyRecordedDamage(result, manager)
	if hp(manager, unit) > 0 {
		t.Errorf("unit HP after apply = %d, want dead", hp(manager, unit))
	}
}

// Bug C11: after a redirect the event describes the damage actually taken, death
// prevention is only asked about a unit that is really dying, and the unit the
// damage was redirected to can die.
func TestSettleHit_RedirectUsesReducedDamage(t *testing.T) {
	manager := setupCombatTestManager(t)
	squadID := createTestSquad(manager, "Defenders")
	target := createTestUnit(manager, squadID, 0, 0, 10, 10, 0).GetID()
	guardian := createTestUnit(manager, squadID, 0, 1, 5, 10, 0).GetID()
	dispatcher := &recordingDispatcher{redirectTo: guardian, redirectFraction: 50}
	result := newResult()

	// 12 damage would kill the 10 HP target on its own; half is redirected.
	event := &combattypes.AttackEvent{DefenderID: target, FinalDamage: 12}
	applied := settleHit(dispatcher, event, target, squadID, 12, result, manager)

	if applied != 6 || event.FinalDamage != 6 {
		t.Errorf("applied=%d event.FinalDamage=%d, want 6 and 6", applied, event.FinalDamage)
	}
	if event.WasKilled || event.DefenderHPBefore != 10 || event.DefenderHPAfter != 4 {
		t.Errorf("event = killed %v, HP %d -> %d; want not killed, 10 -> 4", event.WasKilled, event.DefenderHPBefore, event.DefenderHPAfter)
	}
	if len(dispatcher.overrideCalls) != 1 || dispatcher.overrideCalls[0] != guardian {
		t.Errorf("death prevention asked about %v, want only the guardian %d", dispatcher.overrideCalls, guardian)
	}
	if len(result.Damage.UnitsKilled) != 1 || result.Damage.UnitsKilled[0] != guardian {
		t.Errorf("UnitsKilled = %v, want the guardian %d", result.Damage.UnitsKilled, guardian)
	}
}

// Bugs C2/C3 through the real pipeline: several attackers hit one weak unit; the
// log and the post-damage hooks report exactly one kill.
func TestProcessAttack_ReportsEachDeathOnce(t *testing.T) {
	manager := setupCombatTestManager(t)
	attackers := createTestSquad(manager, "Attackers")
	defenders := createTestSquad(manager, "Defenders")
	target := createTestUnit(manager, defenders, 0, 0, 1, 10, 0).GetID()

	dispatcher := &recordingDispatcher{}
	result := newResult()
	log := &combattypes.CombatLog{}
	index := 0
	for i := 0; i < 3; i++ {
		attacker := createTestUnit(manager, attackers, 0, i, 30, 10, 100).GetID() // dex 100: always hits
		index = ProcessAttackOnTargets(attacker, defenders, []ecs.EntityID{target}, result, log, index, dispatcher, manager)
	}

	if len(log.AttackEvents) != 3 {
		t.Fatalf("got %d attack events, want 3", len(log.AttackEvents))
	}
	kills := 0
	for _, event := range log.AttackEvents {
		if event.WasKilled {
			kills++
		}
	}
	hookKills := 0
	for _, wasKill := range dispatcher.killFlags {
		if wasKill {
			hookKills++
		}
	}
	if kills != 1 || hookKills != 1 || len(result.Damage.UnitsKilled) != 1 {
		t.Errorf("kills in log=%d, in hooks=%d, UnitsKilled=%d; want 1 each", kills, hookKills, len(result.Damage.UnitsKilled))
	}
	if !log.AttackEvents[0].WasKilled {
		t.Error("the first hit on a 1 HP unit should be the kill")
	}
}

// Bug C10: healing recorded in the same exchange does not bring back a unit the
// exchange killed, and a lethally hit unit is not chosen as a heal target.
func TestHealing_OnlySurvivorsAreHealed(t *testing.T) {
	manager := setupCombatTestManager(t)
	squadID := createTestSquad(manager, "Defenders")
	dying := createTestUnit(manager, squadID, 0, 0, 5, 20, 0).GetID()
	wounded := createTestUnit(manager, squadID, 0, 1, 5, 20, 0).GetID()
	healerEntity := createTestUnit(manager, squadID, 1, 0, 20, 10, 0)
	healer := healerEntity.GetID()
	common.GetComponentType[*common.Attributes](healerEntity, common.AttributeComponent).Magic = 10
	common.GetComponentType[*squadcore.TargetRowData](healerEntity, squadcore.TargetRowComponent).AttackType = unitdefs.AttackTypeHeal

	result := newResult()
	settleDamage(combattypes.NoopPerkDispatcher{}, dying, squadID, 8, result, manager)

	log := &combattypes.CombatLog{}
	ProcessHealOnTargets(healer, []ecs.EntityID{dying, wounded}, result, log, 0, manager)

	if len(log.HealEvents) != 1 || log.HealEvents[0].TargetID != wounded {
		t.Errorf("heal events = %+v, want one heal on the wounded survivor", log.HealEvents)
	}
	if _, healed := result.Damage.HealingByUnit[dying]; healed {
		t.Error("healing was recorded for a unit already lethally hit")
	}

	// Even if healing is recorded for a unit that then dies, applying it does not revive it.
	result.Damage.HealingByUnit[dying] = 10
	combatmath.ApplyRecordedDamage(result, manager)
	combatmath.ApplyRecordedHealing(result, manager)

	if hp(manager, dying) > 0 {
		t.Errorf("killed unit has %d HP after healing, want dead", hp(manager, dying))
	}
	if hp(manager, wounded) <= 5 {
		t.Errorf("wounded survivor has %d HP, want healed above 5", hp(manager, wounded))
	}
}
