package combatcore

import (
	"game_main/core/common"
	"game_main/tactical/combat/combatmath"
	"game_main/tactical/combat/combattypes"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// counterattackDamageMultiplier returns the damage multiplier for counterattacks from the balance config.
func counterattackDamageMultiplier() float64 {
	return combatmath.CombatBalance.Counterattack.DamageMultiplier
}

// counterattackHitPenalty returns the hit penalty for counterattacks from the balance config.
func counterattackHitPenalty() int {
	return combatmath.CombatBalance.Counterattack.HitPenalty
}

// processAttack is the unified attack processing function. Each target follows
// the same ordered pipeline; the helpers below name each step so the loop body
// reads as orchestration rather than mechanics.
//
//  1. resolveAttackerSquadID    – look up the attacker's squad once per call
//  2. runTargetOverride         – perk-driven target swap (Cleave, etc.)
//  3. applyDamageMods           – per-target attacker/defender modifier hooks
//  4. combatmath.CalculateDamage – core damage roll
//  5. enrichTargetingInfo       – attach grid position + attack mode to the event
//  6. settleHit                 – Guardian Protocol redirect, record damage against
//     pending HP, decide the death once (Resolute may prevent it)
//  7. runPostDamageHooks        – Attacker/Defender post-damage hooks
//
// "Pending HP" is a unit's current HP minus all damage recorded against it so far
// in this exchange (HP itself is not changed until the exchange is applied). It is
// the one basis for whether a unit dies: the event's HP and kill fields,
// DamageRecord.UnitsKilled, the post-damage hooks, WouldSquadSurvive and disposal
// all follow from it. Healing never enters it: damage is resolved first and only
// survivors are healed.
//
// A nil dispatcher is normalized to NoopPerkDispatcher so every helper can call
// the dispatcher unconditionally.
func processAttack(attackerID ecs.EntityID, defenderSquadID ecs.EntityID,
	targetIDs []ecs.EntityID, result *combattypes.CombatResult,
	log *combattypes.CombatLog, attackIndex int, modifiers combattypes.DamageModifiers,
	dispatcher combattypes.PerkDispatcher, manager *common.EntityManager) int {

	if dispatcher == nil {
		dispatcher = combattypes.NoopPerkDispatcher{}
	}

	attackerSquadID := resolveAttackerSquadID(attackerID, manager)
	targetIDs = runTargetOverride(dispatcher, attackerID, defenderSquadID, targetIDs, manager)

	for _, defenderID := range targetIDs {
		attackIndex++

		targetModifiers := applyDamageMods(dispatcher, attackerID, defenderID, attackerSquadID, defenderSquadID, modifiers, manager)
		damage, event := combatmath.CalculateDamage(attackerID, defenderID, targetModifiers, dispatcher, manager)
		enrichTargetingInfo(event, attackerID, defenderID, attackIndex, manager)
		damage = settleHit(dispatcher, event, defenderID, defenderSquadID, damage, result, manager)
		runPostDamageHooks(dispatcher, attackerID, defenderID, attackerSquadID, defenderSquadID, damage, event.WasKilled, manager)

		log.AttackEvents = append(log.AttackEvents, *event)
	}

	return attackIndex
}

// resolveAttackerSquadID looks up the squad an attacker belongs to. Returns 0
// if the attacker is not a squad member (e.g., a free-standing entity in a test).
func resolveAttackerSquadID(attackerID ecs.EntityID, manager *common.EntityManager) ecs.EntityID {
	memberData := common.GetComponentTypeByID[*squadcore.SquadMemberData](manager, attackerID, squadcore.SquadMemberComponent)
	if memberData == nil {
		return 0
	}
	return memberData.SquadID
}

// runTargetOverride lets attacker perks (Cleave, Precision Strike) mutate the
// target list before damage rolls. Skips when defenderSquadID==0 because the
// hook can't resolve which squad's perks apply.
func runTargetOverride(dispatcher combattypes.PerkDispatcher, attackerID, defenderSquadID ecs.EntityID,
	targetIDs []ecs.EntityID, manager *common.EntityManager) []ecs.EntityID {
	if defenderSquadID == 0 {
		return targetIDs
	}
	return dispatcher.TargetOverride(attackerID, defenderSquadID, targetIDs, manager)
}

// applyDamageMods runs both AttackerDamageMod and DefenderDamageMod hooks on a
// copy of modifiers and returns the modified copy. The caller-provided
// modifiers are not mutated so the next target sees a fresh starting state.
func applyDamageMods(dispatcher combattypes.PerkDispatcher,
	attackerID, defenderID, attackerSquadID, defenderSquadID ecs.EntityID,
	modifiers combattypes.DamageModifiers, manager *common.EntityManager) combattypes.DamageModifiers {
	out := modifiers
	dispatcher.AttackerDamageMod(attackerID, defenderID, attackerSquadID, defenderSquadID, &out, manager)
	dispatcher.DefenderDamageMod(attackerID, defenderID, attackerSquadID, defenderSquadID, &out, manager)
	return out
}

// enrichTargetingInfo attaches the defender's grid position and the attacker's
// attack-mode tag to a calculated event. Mutates event in place.
func enrichTargetingInfo(event *combattypes.AttackEvent,
	attackerID, defenderID ecs.EntityID, attackIndex int, manager *common.EntityManager) {
	event.AttackIndex = attackIndex
	if defenderPos := common.GetComponentTypeByID[*squadcore.GridPositionData](manager, defenderID, squadcore.GridPositionComponent); defenderPos != nil {
		event.TargetInfo.TargetRow = defenderPos.AnchorRow
		event.TargetInfo.TargetCol = defenderPos.AnchorCol
	}
	if targetData := common.GetComponentTypeByID[*squadcore.TargetRowData](manager, attackerID, squadcore.TargetRowComponent); targetData != nil {
		event.TargetInfo.TargetMode = targetData.AttackType.String()
	}
}

// settleHit applies one calculated hit to the exchange. It runs the Guardian
// Protocol redirect hook (when damage is positive), settles any redirected
// portion against the redirect target, settles the remaining damage against
// defenderID, and writes the outcome into the event: FinalDamage is the damage the
// defender actually takes, and the HP and kill fields come from pending HP.
// Returns the final damage applied to the primary target.
func settleHit(dispatcher combattypes.PerkDispatcher, event *combattypes.AttackEvent,
	defenderID, defenderSquadID ecs.EntityID, damage int,
	result *combattypes.CombatResult, manager *common.EntityManager) int {
	if damage > 0 {
		reducedDmg, redirectTarget, redirectAmt := dispatcher.DamageRedirect(defenderID, defenderSquadID, damage, manager)
		if redirectTarget != 0 && redirectAmt > 0 {
			damage = reducedDmg
			settleDamage(dispatcher, redirectTarget, defenderSquadID, redirectAmt, result, manager)
		}
	}

	event.FinalDamage = damage
	event.DefenderHPBefore, event.DefenderHPAfter, event.WasKilled =
		settleDamage(dispatcher, defenderID, defenderSquadID, damage, result, manager)
	return damage
}

// settleDamage records damage against a unit and decides whether this damage
// kills it. It is the only place a death is decided during an exchange.
//
// A unit is killed by the damage that takes its pending HP from above zero to
// zero or below. At that moment, and only then, the Resolute perk is asked
// whether it prevents the death; if it does, the unit's recorded damage is capped
// so it is left on 1 HP. Damage to a unit that is already at zero pending HP is
// recorded but kills nobody a second time.
//
// Returns the unit's pending HP before and after (never below zero) and whether
// this damage killed it.
func settleDamage(dispatcher combattypes.PerkDispatcher, unitID, fallbackSquadID ecs.EntityID, damage int,
	result *combattypes.CombatResult, manager *common.EntityManager) (hpBefore, hpAfter int, killed bool) {
	attr := common.GetComponentTypeByID[*common.Attributes](manager, unitID, common.AttributeComponent)
	if attr == nil {
		result.Damage.DamageByUnit[unitID] += damage
		return 0, 0, false
	}

	hpBefore = attr.CurrentHealth - result.Damage.DamageByUnit[unitID]
	result.Damage.DamageByUnit[unitID] += damage

	if hpBefore <= 0 {
		// Already lethally hit earlier in this exchange.
		return 0, 0, false
	}

	hpAfter = hpBefore - damage
	if hpAfter > 0 {
		return hpBefore, hpAfter, false
	}

	squadID := fallbackSquadID
	if member := common.GetComponentTypeByID[*squadcore.SquadMemberData](manager, unitID, squadcore.SquadMemberComponent); member != nil {
		squadID = member.SquadID
	}
	if dispatcher.DeathOverride(unitID, squadID, manager) {
		result.Damage.DamageByUnit[unitID] = attr.CurrentHealth - 1
		return hpBefore, 1, false
	}

	result.Damage.UnitsKilled = append(result.Damage.UnitsKilled, unitID)
	return hpBefore, 0, true
}

// pendingHP returns a unit's HP once the damage recorded so far in this exchange
// is applied, and false if the unit has no attributes.
func pendingHP(unitID ecs.EntityID, result *combattypes.CombatResult, manager *common.EntityManager) (int, bool) {
	attr := common.GetComponentTypeByID[*common.Attributes](manager, unitID, common.AttributeComponent)
	if attr == nil {
		return 0, false
	}
	return attr.CurrentHealth - result.Damage.DamageByUnit[unitID], true
}

// runPostDamageHooks fires the AttackerPostDamage + DefenderPostDamage hooks.
// Runs after settleHit so wasKill is the settled outcome: true exactly once per
// unit, on the hit that killed it, and false if Resolute prevented the death.
func runPostDamageHooks(dispatcher combattypes.PerkDispatcher,
	attackerID, defenderID, attackerSquadID, defenderSquadID ecs.EntityID,
	damage int, wasKill bool, manager *common.EntityManager) {
	dispatcher.AttackerPostDamage(attackerID, defenderID, attackerSquadID, defenderSquadID, damage, wasKill, manager)
	dispatcher.DefenderPostDamage(attackerID, defenderID, attackerSquadID, defenderSquadID, damage, wasKill, manager)
}

// ProcessAttackOnTargets applies damage to all targets and creates combat events.
func ProcessAttackOnTargets(attackerID ecs.EntityID, defenderSquadID ecs.EntityID,
	targetIDs []ecs.EntityID, result *combattypes.CombatResult,
	log *combattypes.CombatLog, attackIndex int, dispatcher combattypes.PerkDispatcher, manager *common.EntityManager) int {

	modifiers := combattypes.NewAttackModifiers()
	return processAttack(attackerID, defenderSquadID, targetIDs, result, log, attackIndex, modifiers, dispatcher, manager)
}

// ProcessCounterattackOnTargets applies counterattack damage with penalties.
func ProcessCounterattackOnTargets(attackerID ecs.EntityID, defenderSquadID ecs.EntityID,
	targetIDs []ecs.EntityID, result *combattypes.CombatResult,
	log *combattypes.CombatLog, attackIndex int, modifiers combattypes.DamageModifiers, dispatcher combattypes.PerkDispatcher, manager *common.EntityManager) int {

	return processAttack(attackerID, defenderSquadID, targetIDs, result, log, attackIndex, modifiers, dispatcher, manager)
}

// ProcessHealOnTargets iterates heal targets, calculates healing, and records events.
// Returns updated attackIndex.
func ProcessHealOnTargets(healerID ecs.EntityID, targetIDs []ecs.EntityID, result *combattypes.CombatResult,
	log *combattypes.CombatLog, attackIndex int, manager *common.EntityManager) int {

	for _, targetID := range targetIDs {
		// Damage is resolved before healing and only survivors are healed, so a
		// unit already lethally hit in this exchange is not a heal target.
		if hp, ok := pendingHP(targetID, result, manager); ok && hp <= 0 {
			continue
		}

		attackIndex++

		healAmount, event := combatmath.CalculateHealing(healerID, targetID, manager)
		event.AttackIndex = attackIndex

		if healAmount > 0 {
			// Record healing (accumulated per unit)
			result.Damage.HealingByUnit[targetID] += healAmount
		}

		log.HealEvents = append(log.HealEvents, *event)
		log.TotalHealing += healAmount
	}

	return attackIndex
}
