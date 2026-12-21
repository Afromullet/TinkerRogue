package artifacts

import (
	"sort"

	"game_main/core/common"

	"github.com/bytearena/ecs"
)

// Per-battle artifact state lives in two ECS components on squad entities. Both
// exist only during combat; ClearCombatState removes them at battle start and at
// teardown.
//
// Charges are per copy. A squad carries at most one copy of an artifact, so the
// charge of "this squad's copy" is recorded on the squad that carries it
// (ArtifactChargeData). Two squads carrying copies of the same artifact each
// have their own charge.
//
// A deferred effect is "this happens to squad X at the start of its next turn".
// It is recorded on squad X (PendingArtifactEffectsData) and consumed by X's own
// turn start, so it cannot fire on the wrong faction's reset.

// ChargeType determines when an artifact charge refreshes.
type ChargeType int

const (
	ChargeOncePerBattle ChargeType = iota
	ChargeOncePerRound
)

// ArtifactChargeData records which of a squad's equipped artifacts have used
// their charge. Keyed by behavior key.
type ArtifactChargeData struct {
	UsedThisBattle map[string]bool
	UsedThisRound  map[string]bool
}

// PendingArtifactEffectsData lists the artifact behaviors that will take effect
// on this squad at the start of its next turn.
type PendingArtifactEffectsData struct {
	Behaviors []string
}

var (
	ArtifactChargeComponent         *ecs.Component
	PendingArtifactEffectsComponent *ecs.Component

	artifactChargeTag ecs.Tag
	pendingEffectsTag ecs.Tag
)

// IsChargeAvailable reports whether the copy of an artifact carried by squadID
// still has its charge.
func IsChargeAvailable(squadID ecs.EntityID, behavior string, manager *common.EntityManager) bool {
	data := common.GetComponentTypeByID[*ArtifactChargeData](manager, squadID, ArtifactChargeComponent)
	return data == nil || (!data.UsedThisBattle[behavior] && !data.UsedThisRound[behavior])
}

// useCharge spends the charge of the copy carried by squadID.
func useCharge(squadID ecs.EntityID, behavior string, chargeType ChargeType, manager *common.EntityManager) {
	entity := manager.FindEntityByID(squadID)
	if entity == nil {
		return
	}
	data := common.GetComponentType[*ArtifactChargeData](entity, ArtifactChargeComponent)
	if data == nil {
		data = &ArtifactChargeData{UsedThisBattle: map[string]bool{}, UsedThisRound: map[string]bool{}}
		entity.AddComponent(ArtifactChargeComponent, data)
	}
	switch chargeType {
	case ChargeOncePerBattle:
		data.UsedThisBattle[behavior] = true
	case ChargeOncePerRound:
		data.UsedThisRound[behavior] = true
	}
}

// SquadWithCharge returns the first of the given squads that carries the artifact
// and still has its charge, or 0 if none does.
func SquadWithCharge(squadIDs []ecs.EntityID, behavior string, manager *common.EntityManager) ecs.EntityID {
	for _, squadID := range squadIDs {
		if HasArtifactBehavior(squadID, behavior, manager) && IsChargeAvailable(squadID, behavior, manager) {
			return squadID
		}
	}
	return 0
}

// RefreshRoundCharges gives back every once-per-round charge. Called at the end of each turn.
func RefreshRoundCharges(manager *common.EntityManager) {
	for _, result := range manager.World.Query(artifactChargeTag) {
		if data := common.GetComponentType[*ArtifactChargeData](result.Entity, ArtifactChargeComponent); data != nil {
			data.UsedThisRound = map[string]bool{}
		}
	}
}

// queuePendingEffect records that a behavior will take effect on a squad at the
// start of its next turn.
func queuePendingEffect(targetSquadID ecs.EntityID, behavior string, manager *common.EntityManager) {
	entity := manager.FindEntityByID(targetSquadID)
	if entity == nil {
		return
	}
	data := common.GetComponentType[*PendingArtifactEffectsData](entity, PendingArtifactEffectsComponent)
	if data == nil {
		data = &PendingArtifactEffectsData{}
		entity.AddComponent(PendingArtifactEffectsComponent, data)
	}
	data.Behaviors = append(data.Behaviors, behavior)
}

// consumePendingEffect removes a behavior's pending effects from a squad and
// returns how many there were (two copies used on the same squad queue two).
func consumePendingEffect(squadID ecs.EntityID, behavior string, manager *common.EntityManager) int {
	data := common.GetComponentTypeByID[*PendingArtifactEffectsData](manager, squadID, PendingArtifactEffectsComponent)
	if data == nil {
		return 0
	}
	count := 0
	kept := data.Behaviors[:0]
	for _, key := range data.Behaviors {
		if key == behavior {
			count++
			continue
		}
		kept = append(kept, key)
	}
	data.Behaviors = kept
	return count
}

// HasPendingEffects reports whether a squad has any effect waiting for its next turn.
func HasPendingEffects(squadID ecs.EntityID, manager *common.EntityManager) bool {
	data := common.GetComponentTypeByID[*PendingArtifactEffectsData](manager, squadID, PendingArtifactEffectsComponent)
	return data != nil && len(data.Behaviors) > 0
}

// pendingBehaviors returns the behaviors with an effect waiting on any of the
// given squads, sorted, without repeats.
func pendingBehaviors(squadIDs []ecs.EntityID, manager *common.EntityManager) []string {
	seen := make(map[string]bool)
	var keys []string
	for _, squadID := range squadIDs {
		data := common.GetComponentTypeByID[*PendingArtifactEffectsData](manager, squadID, PendingArtifactEffectsComponent)
		if data == nil {
			continue
		}
		for _, key := range data.Behaviors {
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}
	sort.Strings(keys)
	return keys
}

// ClearCombatState removes all per-battle artifact state (charges used and
// effects pending) from every squad. Called when a battle starts and when it is
// torn down, so nothing carries over between battles.
func ClearCombatState(manager *common.EntityManager) {
	for _, result := range manager.World.Query(artifactChargeTag) {
		result.Entity.RemoveComponent(ArtifactChargeComponent)
	}
	for _, result := range manager.World.Query(pendingEffectsTag) {
		result.Entity.RemoveComponent(PendingArtifactEffectsComponent)
	}
}
