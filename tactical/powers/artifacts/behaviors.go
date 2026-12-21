// Package artifacts — major artifact behaviors.
//
// Each major artifact has exactly one behavior type in this file. Effect
// timing varies:
//   - Immediate: Activate mutates state now (TwinStrike, ChainOfCommand, EchoDrums).
//   - Reactive:  OnAttackComplete mutates state when an event fires (EngagementChains).
//   - Deferred:  Activate records a pending effect on each affected squad;
//     OnPostReset applies it at that squad's next turn start
//     (DeadlockShackles, SaboteursHourglass).
//
// The deferred pattern is factored into requireCharge + activateWithPending +
// activateAgainstAllEnemies + applyPendingEffects below. Charges and pending
// effects are ECS state on squads; see combatstate.go.
//
// Charge ordering: behaviors that consume a charge MUST do so AFTER all
// validation has passed and BEFORE mutating any combat state. The check
// (requireCharge) happens first as a cheap precondition; the commit
// (UseCharge) happens last in the validation sequence, just before mutation.
// A panic between mutation and charge would leave the player with mutated
// state and no charge consumed; a precondition failing after the charge is
// consumed would leave the inverse — a spent charge with no observable
// effect — which is less destructive and easier to detect.
package artifacts

import (
	"fmt"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/combat/combattypes"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

func init() {
	RegisterBehavior(&EngagementChainsBehavior{})
	RegisterBehavior(&SaboteursHourglassBehavior{})
	RegisterBehavior(&TwinStrikeBehavior{})
	RegisterBehavior(&DeadlockShacklesBehavior{})
	RegisterBehavior(&ChainOfCommandBehavior{})
	RegisterBehavior(&EchoDrumsBehavior{})
}

// ========================================
// Shared helpers (charge + pending flow)
// ========================================

// requireCharge checks that the acting squad's copy still has its charge,
// returning a standard error if not.
func requireCharge(ctx *BehaviorContext, behaviorKey string) error {
	if !IsChargeAvailable(ctx.SourceSquadID, behaviorKey, ctx.Manager) {
		return fmt.Errorf("%s has no charge available", behaviorKey)
	}
	return nil
}

// activateWithPending is the common pattern for behaviors that spend a charge
// and take effect on one squad at the start of its next turn (Deadlock).
func activateWithPending(ctx *BehaviorContext, behaviorKey string, chargeType ChargeType, targetSquadID ecs.EntityID) error {
	if err := requireCharge(ctx, behaviorKey); err != nil {
		return err
	}
	ctx.UseCharge(behaviorKey, chargeType)
	queuePendingEffect(targetSquadID, behaviorKey, ctx.Manager)
	return nil
}

// activateAgainstAllEnemies is the common pattern for behaviors that spend a
// charge and take effect on every living enemy squad at the start of its next
// turn (Saboteur). "Enemy" is every faction other than the acting squad's.
func activateAgainstAllEnemies(ctx *BehaviorContext, behaviorKey string, chargeType ChargeType) error {
	if err := requireCharge(ctx, behaviorKey); err != nil {
		return err
	}
	ctx.UseCharge(behaviorKey, chargeType)

	ownFaction := combatstate.GetSquadFaction(ctx.SourceSquadID, ctx.Manager)
	for _, factionID := range combatstate.GetAllFactions(ctx.Manager) {
		if factionID == ownFaction {
			continue
		}
		for _, squadID := range combatstate.GetActiveSquadsForFaction(factionID, ctx.Manager) {
			queuePendingEffect(squadID, behaviorKey, ctx.Manager)
		}
	}
	return nil
}

// applyPendingEffects runs applyFn for each of the given squads that has a
// pending effect of this behavior (once per queued effect), and clears them. The squads
// are the ones whose turn is starting, so an effect only ever lands on the squad
// it was queued for.
func applyPendingEffects(
	ctx *BehaviorContext,
	behaviorKey string,
	squadIDs []ecs.EntityID,
	applyFn func(squadID ecs.EntityID),
) {
	for _, sid := range squadIDs {
		count := consumePendingEffect(sid, behaviorKey, ctx.Manager)
		if count == 0 || combatstate.GetActionState(sid, ctx.Manager) == nil {
			continue
		}
		for i := 0; i < count; i++ {
			applyFn(sid)
		}
	}
}

// ========================================
// EngagementChainsBehavior — full move action after a kill
// ========================================

type EngagementChainsBehavior struct{ BaseBehavior }

func (EngagementChainsBehavior) BehaviorKey() string { return BehaviorEngagementChains }

func (EngagementChainsBehavior) OnAttackComplete(ctx *BehaviorContext, attackerID, defenderID ecs.EntityID, result *combattypes.CombatResult) {
	if !result.Status.TargetDestroyed || result.Status.AttackerDestroyed {
		return
	}
	if combatstate.GetActionState(attackerID, ctx.Manager) == nil {
		return
	}
	squadSpeed := squadcore.GetSquadMovementSpeedOrDefault(attackerID, ctx.Manager)
	combatstate.RefreshMovement(attackerID, squadSpeed, ctx.Manager)
	ctx.Log(BehaviorEngagementChains, attackerID, fmt.Sprintf("gets full move action (speed %d)", squadSpeed))
}

// ========================================
// SaboteursHourglassBehavior — -2 movement to all enemy squads via pending effect
// ========================================

type SaboteursHourglassBehavior struct{ BaseBehavior }

func (SaboteursHourglassBehavior) BehaviorKey() string     { return BehaviorSaboteursHourglass }
func (SaboteursHourglassBehavior) IsPlayerActivated() bool { return true }

// OnPostReset applies -MovementReduction to each squad the activation marked
// (every enemy squad alive when it was activated).
func (SaboteursHourglassBehavior) OnPostReset(ctx *BehaviorContext, factionID ecs.EntityID, squadIDs []ecs.EntityID) {
	applyPendingEffects(ctx, BehaviorSaboteursHourglass, squadIDs,
		func(sid ecs.EntityID) {
			combatstate.ReduceMovement(sid, ArtifactBalance.SaboteursHourglass.MovementReduction, ctx.Manager)
			remaining := combatstate.MovementRemaining(combatstate.GetActionState(sid, ctx.Manager))
			ctx.Log(BehaviorSaboteursHourglass, sid, fmt.Sprintf("movement reduced to %d", remaining))
		})
}

func (SaboteursHourglassBehavior) Activate(ctx *BehaviorContext, _ ecs.EntityID) error {
	if err := activateAgainstAllEnemies(ctx, BehaviorSaboteursHourglass, ChargeOncePerBattle); err != nil {
		return err
	}
	ctx.Log(BehaviorSaboteursHourglass, 0, "activated")
	return nil
}

// ========================================
// TwinStrikeBehavior — grants bonus attack flag to a squad
// ========================================

type TwinStrikeBehavior struct{ BaseBehavior }

func (TwinStrikeBehavior) BehaviorKey() string            { return BehaviorTwinStrike }
func (TwinStrikeBehavior) IsPlayerActivated() bool        { return true }
func (TwinStrikeBehavior) TargetType() BehaviorTargetType { return TargetFriendly }

func (TwinStrikeBehavior) Activate(ctx *BehaviorContext, targetSquadID ecs.EntityID) error {
	if err := requireCharge(ctx, BehaviorTwinStrike); err != nil {
		return err
	}
	actionState := combatstate.GetActionState(targetSquadID, ctx.Manager)
	if actionState == nil {
		return fmt.Errorf("squad %d has no action state", targetSquadID)
	}
	if !actionState.HasActed {
		return fmt.Errorf("squad %d has not attacked yet this turn", targetSquadID)
	}
	ctx.UseCharge(BehaviorTwinStrike, ChargeOncePerBattle)
	combatstate.RestoreAction(targetSquadID, ctx.Manager)
	ctx.Log(BehaviorTwinStrike, targetSquadID, "activated")
	return nil
}

// ========================================
// DeadlockShacklesBehavior — skip enemy squad's entire activation
// ========================================

type DeadlockShacklesBehavior struct{ BaseBehavior }

func (DeadlockShacklesBehavior) BehaviorKey() string            { return BehaviorDeadlockShackles }
func (DeadlockShacklesBehavior) IsPlayerActivated() bool        { return true }
func (DeadlockShacklesBehavior) TargetType() BehaviorTargetType { return TargetEnemy }

func (DeadlockShacklesBehavior) Activate(ctx *BehaviorContext, targetSquadID ecs.EntityID) error {
	if err := activateWithPending(ctx, BehaviorDeadlockShackles, ChargeOncePerBattle, targetSquadID); err != nil {
		return err
	}
	ctx.Log(BehaviorDeadlockShackles, targetSquadID, "activated")
	return nil
}

func (DeadlockShacklesBehavior) OnPostReset(ctx *BehaviorContext, factionID ecs.EntityID, squadIDs []ecs.EntityID) {
	applyPendingEffects(ctx, BehaviorDeadlockShackles, squadIDs,
		func(sid ecs.EntityID) {
			ctx.SetSquadLocked(sid)
			ctx.Log(BehaviorDeadlockShackles, sid, "squad fully locked this turn")
		})
}

// ========================================
// ChainOfCommandBehavior — pass full action to adjacent squad
// ========================================

type ChainOfCommandBehavior struct{ BaseBehavior }

func (ChainOfCommandBehavior) BehaviorKey() string            { return BehaviorChainOfCommand }
func (ChainOfCommandBehavior) IsPlayerActivated() bool        { return true }
func (ChainOfCommandBehavior) TargetType() BehaviorTargetType { return TargetFriendly }
func (ChainOfCommandBehavior) ChargeType() ChargeType         { return ChargeOncePerRound }

func (ChainOfCommandBehavior) Activate(ctx *BehaviorContext, targetSquadID ecs.EntityID) error {
	if err := requireCharge(ctx, BehaviorChainOfCommand); err != nil {
		return err
	}

	// The source is the squad whose copy is being used
	sourceSquadID := ctx.SourceSquadID
	if sourceSquadID == 0 {
		return fmt.Errorf("no squad with %s is acting", BehaviorChainOfCommand)
	}
	if sourceSquadID == targetSquadID {
		return fmt.Errorf("cannot pass action to self")
	}

	// Validate source is fresh (hasn't moved or acted)
	sourceState := combatstate.GetActionState(sourceSquadID, ctx.Manager)
	if sourceState == nil {
		return fmt.Errorf("source squad %d has no action state", sourceSquadID)
	}
	if sourceState.HasActed {
		return fmt.Errorf("source squad %d has already acted", sourceSquadID)
	}
	if combatstate.HasMoved(sourceState) {
		return fmt.Errorf("source squad %d has already moved", sourceSquadID)
	}

	// Validate target has acted
	targetState := combatstate.GetActionState(targetSquadID, ctx.Manager)
	if targetState == nil {
		return fmt.Errorf("target squad %d has no action state", targetSquadID)
	}
	if !targetState.HasActed {
		return fmt.Errorf("target squad %d has not acted yet", targetSquadID)
	}

	squadSpeed := squadcore.GetSquadMovementSpeedOrDefault(targetSquadID, ctx.Manager)
	ctx.UseCharge(BehaviorChainOfCommand, ChargeOncePerRound)

	// Fully spend the source
	ctx.SetSquadLocked(sourceSquadID)

	// Fully reset the target
	ctx.ResetSquadActions(targetSquadID, squadSpeed)

	ctx.Log(BehaviorChainOfCommand, sourceSquadID, fmt.Sprintf("passes full action to squad %d", targetSquadID))
	return nil
}

// ========================================
// EchoDrumsBehavior — bonus movement phase after full move+attack
// ========================================

type EchoDrumsBehavior struct{ BaseBehavior }

func (EchoDrumsBehavior) BehaviorKey() string            { return BehaviorEchoDrums }
func (EchoDrumsBehavior) IsPlayerActivated() bool        { return true }
func (EchoDrumsBehavior) TargetType() BehaviorTargetType { return TargetFriendly }
func (EchoDrumsBehavior) ChargeType() ChargeType         { return ChargeOncePerRound }

func (EchoDrumsBehavior) Activate(ctx *BehaviorContext, targetSquadID ecs.EntityID) error {
	if err := requireCharge(ctx, BehaviorEchoDrums); err != nil {
		return err
	}
	actionState := combatstate.GetActionState(targetSquadID, ctx.Manager)
	if actionState == nil {
		return fmt.Errorf("squad %d has no action state", targetSquadID)
	}
	if !combatstate.HasMoved(actionState) || !actionState.HasActed {
		return fmt.Errorf("squad %d must have moved and attacked first", targetSquadID)
	}
	squadSpeed := squadcore.GetSquadMovementSpeedOrDefault(targetSquadID, ctx.Manager)
	ctx.UseCharge(BehaviorEchoDrums, ChargeOncePerRound)
	combatstate.RefreshMovement(targetSquadID, squadSpeed, ctx.Manager)
	ctx.Log(BehaviorEchoDrums, targetSquadID, fmt.Sprintf("gets bonus movement phase (speed %d)", squadSpeed))
	return nil
}
