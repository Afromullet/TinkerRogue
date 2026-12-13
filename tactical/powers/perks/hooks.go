package perks

import (
	"game_main/tactical/combat/combattypes"
	"game_main/tactical/powers/powercore"

	"github.com/bytearena/ecs"
)

// HookContext bundles common parameters passed to all perk hooks.
// It embeds powercore.PowerContext by value so Manager, Cache, RoundNumber,
// and Logger come from one shared definition. Perk-specific fields
// (attacker/defender identities, damage amount, RoundState) stay on this
// struct. Value embedding keeps zero-value contexts usable in tests.
//
// Some fields may be zero-valued depending on the hook type (e.g. TurnStart
// has no attacker/defender).
type HookContext struct {
	powercore.PowerContext

	AttackerID      ecs.EntityID
	DefenderID      ecs.EntityID
	AttackerSquadID ecs.EntityID
	DefenderSquadID ecs.EntityID
	SquadID         ecs.EntityID // The squad that owns the perk (used by TurnStart, DeathOverride, AttackResolved)
	UnitID          ecs.EntityID // Specific unit (used by DeathOverride, DamageRedirect)
	DamageAmount    int          // Incoming damage (used by DamageRedirect)
	RoundState      *PerkRoundState
}

// PerkBehavior defines the contract for all perk implementations.
// Perks embed BasePerkBehavior and override only the methods they need.
type PerkBehavior interface {
	PerkID() PerkID

	// Damage pipeline hooks.
	//
	// The modifier hooks (AttackerDamageMod, DefenderDamageMod, DefenderCoverMod,
	// CounterMod, TargetOverride) run once per unit-on-unit hit and must be
	// read-only with respect to perk state: they change the modifiers they are
	// handed and nothing else. State that a squad attack uses up or builds up
	// ("next attack" bonuses, stacks, hit counters) changes in AttackResolved,
	// once per squad attack, so every hit of that attack sees the same state.
	AttackerDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers)
	DefenderDamageMod(ctx *HookContext, modifiers *combattypes.DamageModifiers)
	DefenderCoverMod(ctx *HookContext, coverBreakdown *combattypes.CoverBreakdown)
	TargetOverride(ctx *HookContext, defaultTargets []ecs.EntityID) []ecs.EntityID
	CounterMod(ctx *HookContext, modifiers *combattypes.DamageModifiers) (skipCounter bool)
	AttackerPostDamage(ctx *HookContext, damageDealt int, wasKill bool)
	DefenderPostDamage(ctx *HookContext, damageDealt int, wasKill bool)
	TurnStart(ctx *HookContext)
	// AttackResolved runs once after a squad attack action (the attack and any
	// counterattack) has been applied, for the perks of both squads involved.
	// ctx.SquadID is the perk's owner; ctx.AttackerSquadID is the squad that
	// took the attack action and ctx.DefenderSquadID the squad it attacked.
	AttackResolved(ctx *HookContext)
	DamageRedirect(ctx *HookContext) (reducedDamage int, redirectTargetID ecs.EntityID, redirectAmount int)
	DeathOverride(ctx *HookContext) (preventDeath bool)
}

// BasePerkBehavior provides no-op defaults. Concrete perks embed this
// and override only the hooks they need.
type BasePerkBehavior struct{}

func (BasePerkBehavior) AttackerDamageMod(*HookContext, *combattypes.DamageModifiers) {}
func (BasePerkBehavior) DefenderDamageMod(*HookContext, *combattypes.DamageModifiers) {}
func (BasePerkBehavior) DefenderCoverMod(*HookContext, *combattypes.CoverBreakdown)   {}
func (BasePerkBehavior) AttackerPostDamage(*HookContext, int, bool)                   {}
func (BasePerkBehavior) DefenderPostDamage(*HookContext, int, bool)                   {}
func (BasePerkBehavior) TurnStart(*HookContext)                                       {}
func (BasePerkBehavior) AttackResolved(*HookContext)                                  {}
func (BasePerkBehavior) CounterMod(*HookContext, *combattypes.DamageModifiers) bool   { return false }
func (BasePerkBehavior) DeathOverride(*HookContext) bool                              { return false }
func (BasePerkBehavior) DamageRedirect(*HookContext) (int, ecs.EntityID, int)         { return 0, 0, 0 }
func (BasePerkBehavior) TargetOverride(_ *HookContext, defaultTargets []ecs.EntityID) []ecs.EntityID {
	return defaultTargets
}

// OwnerAttacked reports, inside AttackResolved, whether the perk's owner is the
// squad that took the attack action (as opposed to the squad it attacked).
func (ctx *HookContext) OwnerAttacked() bool {
	return ctx.SquadID != 0 && ctx.SquadID == ctx.AttackerSquadID
}

// LogPerk routes a perk activation message through the embedded PowerLogger,
// converting the typed PerkID to the string form expected by PowerLogger.
// Nil-safe via the underlying ctx.Log.
func (ctx *HookContext) LogPerk(perkID PerkID, squadID ecs.EntityID, message string) {
	ctx.Log(string(perkID), squadID, message)
}

// IncrementTurnsStationary increments the stationary counter on RoundState,
// capped at max. Encapsulates the monotonic-up-to-max invariant so the cap
// check isn't duplicated at call sites.
func (ctx *HookContext) IncrementTurnsStationary(max int) {
	if ctx.RoundState == nil {
		return
	}
	if ctx.RoundState.TurnsStationary < max {
		ctx.RoundState.TurnsStationary++
	}
}

// perkBehaviorImpls maps each PerkID to its runtime PerkBehavior implementation.
// Populated at init() time by RegisterPerkBehavior. Distinct from the JSON
// metadata map PerkRegistry in registry.go, which stores static definitions.
var perkBehaviorImpls = map[PerkID]PerkBehavior{}

// RegisterPerkBehavior registers a perk behavior by its PerkID.
func RegisterPerkBehavior(b PerkBehavior) {
	perkBehaviorImpls[b.PerkID()] = b
}

// GetPerkBehavior returns the behavior for a perk, or nil if not found.
func GetPerkBehavior(perkID PerkID) PerkBehavior {
	return perkBehaviorImpls[perkID]
}
