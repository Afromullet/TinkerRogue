package artifacts

import (
	"fmt"

	"game_main/core/common"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/combat/combattypes"
	"game_main/tactical/powers/powercore"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// ArtifactDispatcher encapsulates artifact behavior dispatch for combat lifecycle
// events and is the entry point for activating an artifact. It holds no battle
// state: charges and pending effects are ECS components on squads (combatstate.go).
type ArtifactDispatcher struct {
	manager *common.EntityManager
	logger  powercore.PowerLogger
}

// NewArtifactDispatcher constructs a dispatcher.
func NewArtifactDispatcher(manager *common.EntityManager) *ArtifactDispatcher {
	return &ArtifactDispatcher{manager: manager}
}

// SetLogger injects the PowerLogger used by behavior activations.
func (d *ArtifactDispatcher) SetLogger(logger powercore.PowerLogger) {
	d.logger = logger
}

func (d *ArtifactDispatcher) makeBehaviorContext(round int, sourceSquadID ecs.EntityID) *BehaviorContext {
	return NewBehaviorContext(powercore.NewPowerContext(d.manager, round, d.logger), sourceSquadID)
}

// Activate is the one way a faction activates an artifact. It enforces the rules
// itself, so the combat screen, the AI and tests all get the same game:
//
//   - the behavior exists and is one that is activated by choice
//   - combat is active and it is the activating faction's turn
//   - a living squad of that faction has the artifact equipped
//   - one of those squads' copies still has its charge
//   - the target is on the side the artifact works on (none, friendly or enemy)
//
// It then builds the behavior context (manager, current round, the combat logger,
// and the squad whose copy is being used) and runs the behavior, which applies
// its own specific conditions and spends that copy's charge.
func (d *ArtifactDispatcher) Activate(factionID ecs.EntityID, behaviorKey string, targetSquadID ecs.EntityID) error {
	behavior := GetBehavior(behaviorKey)
	if behavior == nil {
		return fmt.Errorf("unknown behavior %q", behaviorKey)
	}
	if !behavior.IsPlayerActivated() {
		return fmt.Errorf("behavior %q is not activated by choice", behaviorKey)
	}

	if !combatstate.IsCombatActive(d.manager) {
		return fmt.Errorf("no active combat")
	}
	if factionID == 0 || combatstate.GetCurrentFaction(d.manager) != factionID {
		return fmt.Errorf("it is not the activating faction's turn")
	}

	factionSquads := combatstate.GetActiveSquadsForFaction(factionID, d.manager)
	if GetFactionSquadWithBehavior(factionSquads, behaviorKey, d.manager) == 0 {
		return fmt.Errorf("no squad in the faction has %s equipped", behaviorKey)
	}

	// Charges are per copy: use the first carrying squad whose copy still has one.
	sourceSquadID := SquadWithCharge(factionSquads, behaviorKey, d.manager)
	if sourceSquadID == 0 {
		return fmt.Errorf("%s has no charge available", behaviorKey)
	}

	switch behavior.TargetType() {
	case TargetNone:
		targetSquadID = 0
	case TargetFriendly, TargetEnemy:
		targetFaction := combatstate.GetSquadFaction(targetSquadID, d.manager)
		if targetFaction == 0 || squadcore.IsSquadDestroyed(targetSquadID, d.manager) {
			return fmt.Errorf("%s needs a living squad in combat as its target", behaviorKey)
		}
		wantFriendly := behavior.TargetType() == TargetFriendly
		if (targetFaction == factionID) != wantFriendly {
			return fmt.Errorf("%s must target %s squad", behaviorKey, map[bool]string{true: "a friendly", false: "an enemy"}[wantFriendly])
		}
	}

	return activateBehavior(behaviorKey, targetSquadID, d.makeBehaviorContext(currentRound(d.manager), sourceSquadID))
}

// currentRound reads the combat round from the turn state (0 if none).
func currentRound(manager *common.EntityManager) int {
	for _, result := range manager.World.Query(combatstate.TurnStateTag) {
		if turnState := common.GetComponentType[*combatstate.TurnStateData](result.Entity, combatstate.TurnStateComponent); turnState != nil {
			return turnState.CurrentRound
		}
	}
	return 0
}

// CanActivate reports whether the faction has a living squad carrying the
// artifact with its charge available. For display; Activate checks everything.
func (d *ArtifactDispatcher) CanActivate(factionID ecs.EntityID, behaviorKey string) bool {
	factionSquads := combatstate.GetActiveSquadsForFaction(factionID, d.manager)
	return SquadWithCharge(factionSquads, behaviorKey, d.manager) != 0
}

// DispatchPostReset runs at a faction's turn start. It fires OnPostReset for the
// behaviors equipped on that faction's squads, and for the behaviors that have an
// effect waiting on one of those squads (queued by an enemy's activation, e.g.
// Deadlock Shackles). Each behavior fires once.
func (d *ArtifactDispatcher) DispatchPostReset(factionID ecs.EntityID, squadIDs []ecs.EntityID) {
	ctx := d.makeBehaviorContext(0, 0)
	fired := make(map[string]bool)

	// Fire behaviors equipped on squads in this faction
	for _, squadID := range squadIDs {
		for _, b := range GetEquippedBehaviors(squadID, d.manager) {
			key := b.BehaviorKey()
			if !fired[key] {
				fired[key] = true
				b.OnPostReset(ctx, factionID, squadIDs)
			}
		}
	}

	// Fire behaviors with an effect waiting on one of these squads
	for _, key := range pendingBehaviors(squadIDs, d.manager) {
		if fired[key] {
			continue
		}
		if b := GetBehavior(key); b != nil {
			fired[key] = true
			b.OnPostReset(ctx, factionID, squadIDs)
		}
	}
}

// DispatchOnAttackComplete fires OnAttackComplete for behaviors equipped on the attacker.
func (d *ArtifactDispatcher) DispatchOnAttackComplete(attackerID, defenderID ecs.EntityID, result *combattypes.CombatResult) {
	ctx := d.makeBehaviorContext(0, attackerID)
	for _, b := range GetEquippedBehaviors(attackerID, d.manager) {
		b.OnAttackComplete(ctx, attackerID, defenderID, result)
	}
}

// DispatchOnTurnEnd refreshes round charges at the end of a turn. No behavior
// reacts to turn end itself; add a hook to ArtifactBehavior when one does.
func (d *ArtifactDispatcher) DispatchOnTurnEnd(round int) {
	RefreshRoundCharges(d.manager)
}
