// behaviors_per_round.go — per-round stateful perk behaviors.
//
// These behaviors read/write PerkRoundState — either the shared tracking
// fields (MovedThisTurn, AttackedThisTurn, etc.) or the per-turn PerkState
// map. State clears at the owner's turn start via ResetPerkRoundStateTurn. See
// the package comment in behaviors_stateless.go for the taxonomy split.
package perks

import (
	"fmt"

	"game_main/core/common"
	"game_main/tactical/combat/combattypes"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"

	"github.com/bytearena/ecs"
)

func init() {
	RegisterPerkBehavior(&RecklessAssaultBehavior{})
	RegisterPerkBehavior(&StalwartBehavior{})
	RegisterPerkBehavior(&FortifyBehavior{})
	RegisterPerkBehavior(&CounterpunchBehavior{})
	RegisterPerkBehavior(&DeadshotsPatienceBehavior{})
	RegisterPerkBehavior(&AdaptiveArmorBehavior{})
	RegisterPerkBehavior(&BloodlustBehavior{})
}

// Reckless Assault: +damage on attack, becomes vulnerable to incoming damage
// until the owner's next turn.

type RecklessAssaultBehavior struct{ BasePerkBehavior }

func (b *RecklessAssaultBehavior) PerkID() PerkID { return PerkRecklessAssault }

// AttackerDamageMod: boosts the owner's attacks (not its counterattacks).
// State: none.
func (b *RecklessAssaultBehavior) AttackerDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) {
	if modifiers.IsCounterattack {
		return
	}
	modifiers.DamageMultiplier *= PerkBalance.RecklessAssault.AttackerMult
	ctx.LogPerk(PerkRecklessAssault, ctx.AttackerSquadID, fmt.Sprintf("+%d%% damage", int((PerkBalance.RecklessAssault.AttackerMult-1)*100)))
}

// AttackResolved: an attack by the owner leaves it vulnerable until its next
// turn start, where ResetPerkRoundStateTurn clears the state.
// State: writes RecklessAssaultState via SetPerkState (per-turn).
func (b *RecklessAssaultBehavior) AttackResolved(ctx *HookContext) {
	if ctx.OwnerAttacked() {
		SetPerkState(ctx.RoundState, PerkRecklessAssault, &RecklessAssaultState{Vulnerable: true})
	}
}

// DefenderDamageMod: increases incoming damage when vulnerable. A counterattack
// against the owner means the owner is attacking right now, so it is already
// vulnerable even though that attack has not been resolved yet.
// State: reads RecklessAssaultState via GetPerkState (per-turn).
func (b *RecklessAssaultBehavior) DefenderDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) {
	state := GetPerkState[*RecklessAssaultState](ctx.RoundState, PerkRecklessAssault)
	if modifiers.IsCounterattack || (state != nil && state.Vulnerable) {
		modifiers.DamageMultiplier *= PerkBalance.RecklessAssault.DefenderMult
		ctx.LogPerk(PerkRecklessAssault, ctx.DefenderSquadID, fmt.Sprintf("+%d%% incoming damage (vulnerable)", int((PerkBalance.RecklessAssault.DefenderMult-1)*100)))
	}
}

// Stalwart: Full-damage counters if the squad did not move.

type StalwartBehavior struct{ BasePerkBehavior }

func (b *StalwartBehavior) PerkID() PerkID { return PerkStalwart }

// CounterMod: full-damage counters if the squad did not move.
// State: reads PerkRoundState.MovedThisTurn (shared tracking).
func (b *StalwartBehavior) CounterMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) bool {
	if !ctx.RoundState.MovedThisTurn {
		modifiers.DamageMultiplier = 1.0 // Override 0.5 default
		ctx.LogPerk(PerkStalwart, ctx.DefenderSquadID, "full-damage counterattack")
	}
	return false
}

// Fortify: Accumulates TurnsStationary, provides cover bonus.

type FortifyBehavior struct{ BasePerkBehavior }

func (b *FortifyBehavior) PerkID() PerkID { return PerkFortify }

// TurnStart: increments stationary counter if squad didn't move.
// State: reads MovedThisTurn, writes TurnsStationary (shared tracking).
func (b *FortifyBehavior) TurnStart(ctx *HookContext) {
	if ctx.RoundState.MovedThisTurn {
		ctx.RoundState.TurnsStationary = 0
	} else {
		ctx.IncrementTurnsStationary(PerkBalance.Fortify.MaxStationaryTurns)
	}
}

// DefenderCoverMod: adds cover based on consecutive stationary turns.
// State: reads PerkRoundState.TurnsStationary (shared tracking).
func (b *FortifyBehavior) DefenderCoverMod(ctx *HookContext, coverBreakdown *combattypes.CoverBreakdown) {
	stationary := ctx.RoundState.TurnsStationary
	if stationary > 0 {
		bonus := float64(stationary) * PerkBalance.Fortify.PerTurnCoverBonus
		coverBreakdown.TotalReduction += bonus
		if coverBreakdown.TotalReduction > 1.0 {
			coverBreakdown.TotalReduction = 1.0
		}
		ctx.LogPerk(PerkFortify, ctx.DefenderSquadID, fmt.Sprintf("+%d%% cover (%d turns stationary)", int(bonus*100), stationary))
	}
}

// Counterpunch: Armed if attacked last turn and didn't attack. +40% damage on
// the squad's next attack (every hit of it).

type CounterpunchBehavior struct{ BasePerkBehavior }

func (b *CounterpunchBehavior) PerkID() PerkID { return PerkCounterpunch }

// TurnStart: arms the counterpunch bonus based on last-turn snapshots.
// State: reads WasAttackedLastTurn, DidNotAttackLastTurn (shared snapshots);
//
//	writes CounterpunchState via SetPerkState (per-turn).
func (b *CounterpunchBehavior) TurnStart(ctx *HookContext) {
	ready := ctx.RoundState.WasAttackedLastTurn && ctx.RoundState.DidNotAttackLastTurn
	SetPerkState(ctx.RoundState, PerkCounterpunch, &CounterpunchState{Ready: ready})
}

// AttackerDamageMod: applies +40% damage to the owner's attack while armed.
// Counterattacks neither use nor spend the bonus.
// State: reads CounterpunchState via GetPerkState (per-turn).
func (b *CounterpunchBehavior) AttackerDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) {
	if modifiers.IsCounterattack {
		return
	}
	state := GetPerkState[*CounterpunchState](ctx.RoundState, PerkCounterpunch)
	if state != nil && state.Ready {
		modifiers.DamageMultiplier *= PerkBalance.Counterpunch.DamageMult
		ctx.LogPerk(PerkCounterpunch, ctx.AttackerSquadID, fmt.Sprintf("+%d%% damage (retaliating)", int((PerkBalance.Counterpunch.DamageMult-1)*100)))
	}
}

// AttackResolved: the owner's attack spends the bonus.
// State: writes CounterpunchState (per-turn).
func (b *CounterpunchBehavior) AttackResolved(ctx *HookContext) {
	if !ctx.OwnerAttacked() {
		return
	}
	if state := GetPerkState[*CounterpunchState](ctx.RoundState, PerkCounterpunch); state != nil {
		state.Ready = false
	}
}

// Deadshot's Patience: Armed if idle last turn. +50% damage, +20 accuracy for
// the ranged/magic units of the squad's next attack.

type DeadshotsPatienceBehavior struct{ BasePerkBehavior }

func (b *DeadshotsPatienceBehavior) PerkID() PerkID { return PerkDeadshotsPatience }

// TurnStart: arms the deadshot bonus if the squad was idle last turn.
// State: reads WasIdleLastTurn (shared snapshot);
//
//	writes DeadshotState via SetPerkState (per-turn).
func (b *DeadshotsPatienceBehavior) TurnStart(ctx *HookContext) {
	ready := ctx.RoundState.WasIdleLastTurn
	SetPerkState(ctx.RoundState, PerkDeadshotsPatience, &DeadshotState{Ready: ready})
}

// AttackerDamageMod: applies +50% damage and +20 accuracy for ranged/magic attacks
// while armed. Counterattacks neither use nor spend the bonus.
// State: reads DeadshotState via GetPerkState (per-turn).
func (b *DeadshotsPatienceBehavior) AttackerDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) {
	if modifiers.IsCounterattack {
		return
	}
	state := GetPerkState[*DeadshotState](ctx.RoundState, PerkDeadshotsPatience)
	if state == nil || !state.Ready {
		return
	}
	targetData := common.GetComponentTypeByID[*squadcore.TargetRowData](
		ctx.Manager, ctx.AttackerID, squadcore.TargetRowComponent,
	)
	if targetData == nil {
		return
	}
	if targetData.AttackType == unitdefs.AttackTypeRanged || targetData.AttackType == unitdefs.AttackTypeMagic {
		modifiers.DamageMultiplier *= PerkBalance.DeadshotsPatience.DamageMult
		modifiers.HitModifier -= PerkBalance.DeadshotsPatience.AccuracyBonus
		ctx.LogPerk(PerkDeadshotsPatience, ctx.AttackerSquadID, fmt.Sprintf("+%d%% damage, +%d accuracy (patient shot)", int((PerkBalance.DeadshotsPatience.DamageMult-1)*100), PerkBalance.DeadshotsPatience.AccuracyBonus))
	}
}

// AttackResolved: the owner's attack spends the bonus.
// State: writes DeadshotState (per-turn).
func (b *DeadshotsPatienceBehavior) AttackResolved(ctx *HookContext) {
	if !ctx.OwnerAttacked() {
		return
	}
	if state := GetPerkState[*DeadshotState](ctx.RoundState, PerkDeadshotsPatience); state != nil {
		state.Ready = false
	}
}

// Adaptive Armor: Reduces damage from squads that have already attacked the
// owner since its last turn start.

type AdaptiveArmorBehavior struct{ BasePerkBehavior }

func (b *AdaptiveArmorBehavior) PerkID() PerkID { return PerkAdaptiveArmor }

// DefenderDamageMod: reduces damage by the number of earlier attacks from the
// same squad. Every hit of one attack gets the same reduction.
// State: reads AdaptiveArmorState via GetPerkState (per-turn).
func (b *AdaptiveArmorBehavior) DefenderDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) {
	state := GetPerkState[*AdaptiveArmorState](ctx.RoundState, PerkAdaptiveArmor)
	if state == nil {
		return
	}
	hits := state.AttackedBy[ctx.AttackerSquadID]
	if hits > PerkBalance.AdaptiveArmor.MaxHits {
		hits = PerkBalance.AdaptiveArmor.MaxHits
	}
	if hits > 0 {
		reduction := float64(hits) * PerkBalance.AdaptiveArmor.PerHitReduction
		modifiers.DamageMultiplier *= (1.0 - reduction)
		ctx.LogPerk(PerkAdaptiveArmor, ctx.DefenderSquadID, fmt.Sprintf("-%d%% damage (attack %d from same squad)", int(reduction*100), hits+1))
	}
}

// AttackResolved: counts one attack from the attacking squad.
// State: writes AdaptiveArmorState via GetOrInitPerkState (per-turn).
func (b *AdaptiveArmorBehavior) AttackResolved(ctx *HookContext) {
	if ctx.OwnerAttacked() {
		return
	}
	state := GetOrInitPerkState(ctx.RoundState, PerkAdaptiveArmor, func() *AdaptiveArmorState {
		return &AdaptiveArmorState{AttackedBy: make(map[ecs.EntityID]int)}
	})
	state.AttackedBy[ctx.AttackerSquadID]++
}

// Bloodlust: +damage based on kills since the owner's last turn start.

type BloodlustBehavior struct{ BasePerkBehavior }

func (b *BloodlustBehavior) PerkID() PerkID { return PerkBloodlust }

// AttackerPostDamage: tracks kills. (A post-damage hook, not a modifier hook, so
// it may write state; it sees each death exactly once.)
// State: writes BloodlustState via SetPerkState (per-turn).
func (b *BloodlustBehavior) AttackerPostDamage(ctx *HookContext, damageDealt int, wasKill bool) {
	if wasKill {
		state := GetOrInitPerkState(ctx.RoundState, PerkBloodlust, func() *BloodlustState {
			return &BloodlustState{}
		})
		state.KillsThisRound++
	}
}

// AttackerDamageMod: applies bonus damage based on kills so far.
// State: reads BloodlustState via GetPerkState (per-turn).
func (b *BloodlustBehavior) AttackerDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) {
	state := GetPerkState[*BloodlustState](ctx.RoundState, PerkBloodlust)
	if state != nil && state.KillsThisRound > 0 {
		bonus := 1.0 + float64(state.KillsThisRound)*PerkBalance.Bloodlust.PerKillBonus
		modifiers.DamageMultiplier *= bonus
		ctx.LogPerk(PerkBloodlust, ctx.AttackerSquadID, fmt.Sprintf("+%d%% damage (%d kills)", int((bonus-1)*100), state.KillsThisRound))
	}
}
