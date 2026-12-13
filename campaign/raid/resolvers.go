package raid

import (
	"game_main/core/common"
	"game_main/mind/combatlifecycle"
)

// RaidEncounterResolver resolves a raid room outcome. Built eagerly by
// RaidCombatStarter.Prepare and run by the standard ExecuteResolution pipeline
// at exit time. On victory it marks the room cleared and computes the room
// reward. On defeat it does nothing: what a lost room means for the raid is
// decided by RaidRunner, which owns every raid status change.
type RaidEncounterResolver struct {
	RoomNodeID int
}

func (r *RaidEncounterResolver) Resolve(manager *common.EntityManager, ctx combatlifecycle.ResolutionContext) *combatlifecycle.ResolutionResult {
	if !ctx.Outcome.IsPlayerVictory {
		return &combatlifecycle.ResolutionResult{}
	}

	raidState := GetRaidState(manager)
	if raidState == nil {
		return nil
	}

	room := GetRoomData(manager, r.RoomNodeID, raidState.CurrentFloor)
	if room == nil {
		return nil
	}

	MarkRoomCleared(manager, room.NodeID, room.FloorNumber)

	// Calculate room reward (pipeline grants it)
	reward, target := calculateRoomReward(manager, raidState, room.RoomType)

	return &combatlifecycle.ResolutionResult{
		Rewards: reward,
		Target:  target,
	}
}
