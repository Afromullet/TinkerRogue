package artifacts

import (
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/powers/powercore"

	"github.com/bytearena/ecs"
)

// BehaviorContext bundles runtime dependencies for artifact behavior hooks.
// It embeds powercore.PowerContext by value so the shared fields (Manager,
// RoundNumber, Logger) live in one place. Value embedding keeps zero-value
// contexts usable in tests without additional nil checks.
//
// SourceSquadID is the squad whose copy of the artifact is acting: the squad
// chosen by ArtifactDispatcher.Activate, or the attacker for OnAttackComplete.
// Charges are spent on that squad's copy. It is 0 for turn-start dispatch, where
// no particular copy is acting.
type BehaviorContext struct {
	powercore.PowerContext
	SourceSquadID ecs.EntityID
}

// NewBehaviorContext wraps an existing PowerContext with the acting squad.
// A nil power argument is treated as a zero-valued PowerContext.
func NewBehaviorContext(power *powercore.PowerContext, sourceSquadID ecs.EntityID) *BehaviorContext {
	ctx := &BehaviorContext{SourceSquadID: sourceSquadID}
	if power != nil {
		ctx.PowerContext = *power
	}
	return ctx
}

// UseCharge spends the charge of the acting squad's copy of an artifact.
func (ctx *BehaviorContext) UseCharge(behaviorKey string, chargeType ChargeType) {
	useCharge(ctx.SourceSquadID, behaviorKey, chargeType, ctx.Manager)
}

// SetSquadLocked fully locks a squad so it cannot move or act this turn.
func (ctx *BehaviorContext) SetSquadLocked(squadID ecs.EntityID) {
	combatstate.EndSquadTurn(squadID, ctx.Manager)
}

// ResetSquadActions fully resets a squad's action state with the given movement speed.
func (ctx *BehaviorContext) ResetSquadActions(squadID ecs.EntityID, speed int) {
	combatstate.StartSquadTurn(squadID, speed, ctx.Manager)
}
