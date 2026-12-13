// behaviors_per_battle.go — per-battle stateful perk behaviors.
//
// These behaviors read/write PerkBattleState. State persists across rounds
// until CleanupRoundState is called at combat end. See the package comment
// in behaviors_stateless.go for the taxonomy split.
package perks

import (
	"fmt"

	"game_main/core/common"
	"game_main/tactical/combat/combattypes"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

func init() {
	RegisterPerkBehavior(&OpeningSalvoBehavior{})
	RegisterPerkBehavior(&ResoluteBehavior{})
	RegisterPerkBehavior(&GrudgeBearerBehavior{})
}

// Opening Salvo: +35% damage on the squad's first attack of the combat (every hit of it).

type OpeningSalvoBehavior struct{ BasePerkBehavior }

func (b *OpeningSalvoBehavior) PerkID() PerkID { return PerkOpeningSalvo }

// AttackerDamageMod: +35% damage until the squad has completed an attack.
// State: reads OpeningSalvoState via GetBattleState (per-battle).
func (b *OpeningSalvoBehavior) AttackerDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) {
	if modifiers.IsCounterattack {
		return
	}
	state := GetBattleState[*OpeningSalvoState](ctx.RoundState, PerkOpeningSalvo)
	if state != nil && state.HasAttackedThisCombat {
		return
	}
	modifiers.DamageMultiplier *= PerkBalance.OpeningSalvo.DamageMult
	ctx.LogPerk(PerkOpeningSalvo, ctx.AttackerSquadID, fmt.Sprintf("+%d%% damage (opening attack)", int((PerkBalance.OpeningSalvo.DamageMult-1)*100)))
}

// AttackResolved: the owner's first attack spends the bonus for the rest of the combat.
// State: writes OpeningSalvoState via SetBattleState (per-battle).
func (b *OpeningSalvoBehavior) AttackResolved(ctx *HookContext) {
	if ctx.OwnerAttacked() {
		SetBattleState(ctx.RoundState, PerkOpeningSalvo, &OpeningSalvoState{HasAttackedThisCombat: true})
	}
}

// Resolute: Prevents death once per combat if unit had >50% HP at round start.

type ResoluteBehavior struct{ BasePerkBehavior }

func (b *ResoluteBehavior) PerkID() PerkID { return PerkResolute }

// TurnStart: snapshots current HP for the resolute death-save check.
// State: writes ResoluteState.RoundStartHP via GetBattleState/SetBattleState (per-battle).
func (b *ResoluteBehavior) TurnStart(ctx *HookContext) {
	state := GetOrInitBattleState(ctx.RoundState, PerkResolute, func() *ResoluteState {
		return &ResoluteState{
			Used:         make(map[ecs.EntityID]bool),
			RoundStartHP: make(map[ecs.EntityID]int),
		}
	})
	for _, uid := range squadcore.GetUnitIDsInSquad(ctx.SquadID, ctx.Manager) {
		attr := squadcore.GetAliveUnitAttributes(uid, ctx.Manager)
		if attr != nil {
			state.RoundStartHP[uid] = attr.CurrentHealth
		}
	}
}

// DeathOverride: prevents death if the unit had >50% HP at round start (once per battle).
// State: reads/writes ResoluteState via GetBattleState (per-battle).
func (b *ResoluteBehavior) DeathOverride(ctx *HookContext) bool {
	state := GetBattleState[*ResoluteState](ctx.RoundState, PerkResolute)
	if state == nil {
		return false
	}
	if state.Used[ctx.UnitID] {
		return false
	}
	attr := common.GetComponentTypeByID[*common.Attributes](
		ctx.Manager, ctx.UnitID, common.AttributeComponent,
	)
	if attr == nil {
		return false
	}
	roundStartHP, ok := state.RoundStartHP[ctx.UnitID]
	if !ok {
		return false
	}
	maxHP := attr.GetMaxHealth()
	if maxHP > 0 && float64(roundStartHP)/float64(maxHP) > PerkBalance.Resolute.HPThreshold {
		state.Used[ctx.UnitID] = true
		ctx.LogPerk(PerkResolute, ctx.SquadID, "unit survives lethal damage at 1 HP")
		return true
	}
	return false
}

// Grudge Bearer: +damage per grudge stack. One stack per squad attack action in
// which an enemy squad damaged the owner.

type GrudgeBearerBehavior struct{ BasePerkBehavior }

func (b *GrudgeBearerBehavior) PerkID() PerkID { return PerkGrudgeBearer }

// DefenderPostDamage: notes which enemy squad hurt the owner in this exchange.
// (A post-damage hook, not a modifier hook, so it may write state.)
// State: writes GrudgeBearerState.HurtBy via GetOrInitBattleState (per-battle).
func (b *GrudgeBearerBehavior) DefenderPostDamage(ctx *HookContext, damageDealt int, wasKill bool) {
	if damageDealt <= 0 {
		return
	}
	state := grudgeState(ctx)
	if state.HurtBy == nil {
		state.HurtBy = make(map[ecs.EntityID]bool)
	}
	state.HurtBy[ctx.AttackerSquadID] = true
}

// AttackResolved: each squad that hurt the owner in this exchange adds one stack,
// up to the cap. Stacks are not added mid-exchange, so they do not cap out inside
// a single attack.
// State: writes GrudgeBearerState via GetBattleState (per-battle).
func (b *GrudgeBearerBehavior) AttackResolved(ctx *HookContext) {
	state := GetBattleState[*GrudgeBearerState](ctx.RoundState, PerkGrudgeBearer)
	if state == nil {
		return
	}
	for squadID := range state.HurtBy {
		if state.Stacks[squadID] < PerkBalance.GrudgeBearer.MaxStacks {
			state.Stacks[squadID]++
		}
	}
	state.HurtBy = nil
}

func grudgeState(ctx *HookContext) *GrudgeBearerState {
	return GetOrInitBattleState(ctx.RoundState, PerkGrudgeBearer, func() *GrudgeBearerState {
		return &GrudgeBearerState{Stacks: make(map[ecs.EntityID]int)}
	})
}

// AttackerDamageMod: applies +20% damage per grudge stack (max +40%).
// State: reads GrudgeBearerState.Stacks via GetBattleState (per-battle).
func (b *GrudgeBearerBehavior) AttackerDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) {
	state := GetBattleState[*GrudgeBearerState](ctx.RoundState, PerkGrudgeBearer)
	if state != nil {
		stacks := state.Stacks[ctx.DefenderSquadID]
		if stacks > 0 {
			bonus := 1.0 + float64(stacks)*PerkBalance.GrudgeBearer.PerStackBonus
			modifiers.DamageMultiplier *= bonus
			ctx.LogPerk(PerkGrudgeBearer, ctx.AttackerSquadID, fmt.Sprintf("+%d%% damage (%d grudge stacks)", int((bonus-1)*100), stacks))
		}
	}
}
