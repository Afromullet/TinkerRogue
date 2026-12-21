package encounter

import (
	"fmt"

	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/garrison"
	"game_main/campaign/overworld/threat"
	"game_main/core/common"
	"game_main/mind/combatlifecycle"
	"game_main/tactical/commander"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// OverworldCombatResolver resolves standard overworld threat encounters.
// Runtime information (victory, player entity, player squads) is supplied via
// ResolutionContext at exit time, so this resolver can be built eagerly in
// OverworldCombatStarter.Prepare.
//
// EnemyUnitsAtStart is the number of living enemy units when combat began. Dead
// units and destroyed squads are disposed during combat, so casualties cannot be
// counted afterwards; they are the difference between this and who is left.
type OverworldCombatResolver struct {
	ThreatNodeID      ecs.EntityID
	EnemySquadIDs     []ecs.EntityID
	EnemyUnitsAtStart int
}

// countLivingUnits totals the living units in the given squads. A squad that no
// longer exists counts as zero.
func countLivingUnits(manager *common.EntityManager, squadIDs []ecs.EntityID) int {
	total := 0
	for _, squadID := range squadIDs {
		total += squadcore.CountLivingUnitsInSquad(manager, squadID)
	}
	return total
}

func (r *OverworldCombatResolver) Resolve(manager *common.EntityManager, ctx combatlifecycle.ResolutionContext) *combatlifecycle.ResolutionResult {
	// Casualties: who was alive at the start minus who is alive now
	enemyUnitsKilled := r.EnemyUnitsAtStart - countLivingUnits(manager, r.EnemySquadIDs)
	if enemyUnitsKilled < 0 {
		enemyUnitsKilled = 0
	}

	// Find threat node
	threatEntity := manager.FindEntityByID(r.ThreatNodeID)
	if threatEntity == nil {
		fmt.Printf("WARNING: Threat node %d not found for resolution\n", r.ThreatNodeID)
		return nil
	}

	nodeData := common.GetComponentType[*core.OverworldNodeData](threatEntity, core.OverworldNodeComponent)
	if nodeData == nil {
		fmt.Printf("WARNING: Entity %d is not an overworld node\n", r.ThreatNodeID)
		return nil
	}

	if ctx.Outcome.IsPlayerVictory {
		return r.resolveVictory(manager, threatEntity, nodeData, ctx, enemyUnitsKilled)
	}
	return r.resolveDefeat(manager, threatEntity, nodeData)
}

func (r *OverworldCombatResolver) resolveVictory(
	manager *common.EntityManager,
	threatEntity *ecs.Entity,
	nodeData *core.OverworldNodeData,
	ctx combatlifecycle.ResolutionContext,
	enemyUnitsKilled int,
) *combatlifecycle.ResolutionResult {
	damageDealt := enemyUnitsKilled / EnemiesPerIntensityPoint
	oldIntensity := nodeData.Intensity
	currentTick := core.GetCurrentTick(manager)

	rewards := CalculateIntensityReward(oldIntensity)

	target := combatlifecycle.GrantTarget{
		PlayerEntityID: ctx.PlayerEntityID,
		SquadIDs:       ctx.PlayerSquadIDs,
		CommanderIDs:   commandersForSquads(manager, ctx.PlayerSquadIDs),
	}

	if oldIntensity-damageDealt <= 0 {
		threat.DestroyThreatNode(manager, threatEntity)

		core.LogEvent(core.EventCombatResolved, currentTick, r.ThreatNodeID,
			fmt.Sprintf("Combat victory - Threat %d destroyed", r.ThreatNodeID),
			map[string]interface{}{
				"victory":           true,
				"intensity_reduced": oldIntensity,
				"rewards_gold":      rewards.Gold,
				"rewards_xp":        rewards.Experience,
			})

		fmt.Printf("Threat %d destroyed! Rewards: %d gold, %d XP\n",
			r.ThreatNodeID, rewards.Gold, rewards.Experience)

		return &combatlifecycle.ResolutionResult{
			Rewards: rewards,
			Target:  target,
		}
	}

	// Weakened but not destroyed — partial rewards. The influence radius shrinks
	// with the intensity.
	threat.SetThreatIntensity(threatEntity, nodeData, oldIntensity-damageDealt)
	partialRewards := rewards.Scale(0.5)
	nodeData.GrowthProgress = 0.0

	core.LogEvent(core.EventCombatResolved, currentTick, r.ThreatNodeID,
		fmt.Sprintf("Combat victory - Threat %d weakened to intensity %d", r.ThreatNodeID, nodeData.Intensity),
		map[string]interface{}{
			"victory":           true,
			"intensity_reduced": damageDealt,
			"new_intensity":     nodeData.Intensity,
			"rewards_gold":      partialRewards.Gold,
			"rewards_xp":        partialRewards.Experience,
		})

	fmt.Printf("Threat %d weakened to intensity %d. Partial rewards: %d gold, %d XP\n",
		r.ThreatNodeID, nodeData.Intensity, partialRewards.Gold, partialRewards.Experience)

	return &combatlifecycle.ResolutionResult{
		Rewards: partialRewards,
		Target:  target,
	}
}

func (r *OverworldCombatResolver) resolveDefeat(
	manager *common.EntityManager,
	threatEntity *ecs.Entity,
	nodeData *core.OverworldNodeData,
) *combatlifecycle.ResolutionResult {
	oldIntensity := nodeData.Intensity
	threat.SetThreatIntensity(threatEntity, nodeData, oldIntensity+DefeatIntensityGrowth)
	nodeData.GrowthProgress = 0.0
	currentTick := core.GetCurrentTick(manager)

	core.LogEvent(core.EventCombatResolved, currentTick, r.ThreatNodeID,
		fmt.Sprintf("Combat defeat - Threat %d grew to intensity %d", r.ThreatNodeID, nodeData.Intensity),
		map[string]interface{}{
			"victory":       false,
			"old_intensity": oldIntensity,
			"new_intensity": nodeData.Intensity,
		})

	fmt.Printf("Defeated by threat %d! Threat grew to intensity %d\n",
		r.ThreatNodeID, nodeData.Intensity)

	return &combatlifecycle.ResolutionResult{}
}

// commandersForSquads returns the unique commander IDs that own the given
// squads, suitable for combatlifecycle.GrantTarget.CommanderIDs. Squads
// without a resolvable owner are skipped, and a single commander leading
// multiple squads appears only once — both are required by Grant's contract.
func commandersForSquads(manager *common.EntityManager, squadIDs []ecs.EntityID) []ecs.EntityID {
	if len(squadIDs) == 0 {
		return nil
	}
	commanderIDs := make([]ecs.EntityID, 0, len(squadIDs))
	seen := make(map[ecs.EntityID]struct{}, len(squadIDs))
	for _, squadID := range squadIDs {
		cid := commander.FindCommanderForSquad(squadID, manager)
		if cid == 0 {
			continue
		}
		if _, dup := seen[cid]; dup {
			continue
		}
		seen[cid] = struct{}{}
		commanderIDs = append(commanderIDs, cid)
	}
	return commanderIDs
}

// GarrisonDefenseResolver resolves garrison defense encounters.
// PlayerVictory is read from ResolutionContext at exit time.
type GarrisonDefenseResolver struct {
	DefendedNodeID       ecs.EntityID
	AttackingFactionType core.FactionType
}

func (r *GarrisonDefenseResolver) Resolve(manager *common.EntityManager, ctx combatlifecycle.ResolutionContext) *combatlifecycle.ResolutionResult {
	currentTick := core.GetCurrentTick(manager)

	if ctx.Outcome.IsPlayerVictory {
		core.LogEvent(core.EventGarrisonDefended, currentTick, r.DefendedNodeID,
			fmt.Sprintf("Garrison at node %d successfully defended against %s",
				r.DefendedNodeID, r.AttackingFactionType.String()), nil)
		fmt.Printf("Garrison at node %d held! Defense successful.\n", r.DefendedNodeID)

		return &combatlifecycle.ResolutionResult{}
	}

	// Transfer ownership to attacking faction
	newOwner := core.OwnerIDFromFaction(r.AttackingFactionType)
	if err := garrison.TransferNodeOwnership(manager, r.DefendedNodeID, newOwner); err != nil {
		fmt.Printf("ERROR: Failed to transfer node ownership: %v\n", err)
	} else {
		fmt.Printf("Garrison at node %d fell. Node captured by %s.\n", r.DefendedNodeID, newOwner)
	}

	return &combatlifecycle.ResolutionResult{}
}
