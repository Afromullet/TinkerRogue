package raid

import (
	"game_main/core/common"
	"game_main/mind/combatlifecycle"
	"game_main/tactical/squads/squadcore"
)

// RaidEncounterResolver resolves a raid room outcome. Built eagerly by
// RaidCombatStarter.Prepare and run by the standard ExecuteResolution pipeline
// at exit time. On victory it marks the room cleared, advances floor state,
// and computes the room reward. On defeat it flags the raid as
// defeated; rewards stay empty.
type RaidEncounterResolver struct {
	RaidState  *RaidStateData
	RoomNodeID int
}

func (r *RaidEncounterResolver) Resolve(manager *common.EntityManager, ctx combatlifecycle.ResolutionContext) *combatlifecycle.ResolutionResult {
	if !ctx.Outcome.IsPlayerVictory {
		raidState := GetRaidState(manager)
		if raidState != nil {
			raidState.Status = RaidDefeat
		}
		return &combatlifecycle.ResolutionResult{}
	}

	if r.RaidState == nil {
		return nil
	}

	floorNumber := r.RaidState.CurrentFloor

	room := GetRoomData(manager, r.RoomNodeID, floorNumber)
	if room == nil {
		return nil
	}

	MarkRoomCleared(manager, room.NodeID, floorNumber)

	// Check floor completion
	if IsFloorComplete(manager, floorNumber) {
		floorState := GetFloorState(manager, floorNumber)
		if floorState != nil {
			floorState.IsComplete = true
		}
	}

	// Calculate room reward (pipeline grants it)
	reward, target := calculateRoomReward(manager, r.RaidState, room.RoomType)

	return &combatlifecycle.ResolutionResult{
		Rewards: reward,
		Target:  target,
	}
}

// CheckRaidEndConditions evaluates whether the raid should end.
// Returns the appropriate status (RaidActive if still going).
func CheckRaidEndConditions(manager *common.EntityManager) RaidStatus {
	raidState := GetRaidState(manager)
	if raidState == nil {
		return RaidDefeat
	}

	// Check if all player squads are destroyed
	allDestroyed := true
	for _, squadID := range raidState.PlayerSquadIDs {
		if !squadcore.IsSquadDestroyed(squadID, manager) {
			allDestroyed = false
			break
		}
	}
	if allDestroyed {
		return RaidDefeat
	}

	// Check if final floor is complete
	if raidState.CurrentFloor == raidState.TotalFloors {
		if IsFloorComplete(manager, raidState.CurrentFloor) {
			return RaidVictory
		}
	}

	return RaidActive
}
