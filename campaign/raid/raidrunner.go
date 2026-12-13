package raid

import (
	"fmt"

	"game_main/core/common"
	"game_main/mind/combatlifecycle"
	"game_main/mind/encounter"
	"game_main/tactical/commander"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"
	"game_main/world/garrisongen"

	"github.com/bytearena/ecs"
)

// RaidEncounterResult holds the outcome of a raid encounter for GUI display.
type RaidEncounterResult struct {
	RoomName   string
	RoomType   string
	UnitsLost  int
	AlertLevel int
	RewardText string

	// PlayerVictory is false when the player lost the room, which ends the raid.
	PlayerVictory bool
	// RaidStatus is the raid's status after this encounter: RaidActive if the raid
	// goes on, RaidDefeat or RaidVictory if this encounter ended it.
	RaidStatus RaidStatus
}

// RoomOutcome says what selecting a room did.
type RoomOutcome int

const (
	// RoomNeedsDeployment: a combat room. Nothing has happened yet; confirm the
	// deployment and call StartRoomEncounter.
	RoomNeedsDeployment RoomOutcome = iota
	// RoomRested: a rest room was used and is now cleared.
	RoomRested
	// RoomFloorAdvanced: the stairs were taken and the raid is on the next floor.
	RoomFloorAdvanced
	// RoomRaidWon: the final floor's stairs were taken. The raid is over and its
	// entities are gone.
	RoomRaidWon
)

// RaidRunner owns raid progression: starting and resuming a raid, room
// selection, starting room encounters, post-combat processing, floor advance,
// and every way a raid ends. The GUI calls these verbs and redraws; it holds no
// progression rules of its own.
//
// It is NOT an ECS system — it's a service that orchestrates ECS state. Whether a
// raid exists is read from the ECS (the raid state entity), not stored here.
type RaidRunner struct {
	manager          *common.EntityManager
	encounterService *encounter.EncounterService

	// Scratch for the room encounter in progress. encounterInProgress is what lets
	// the post-combat callback tell a raid battle from any other battle.
	encounterInProgress  bool
	currentRoomNodeID    int
	preCombatAliveCounts map[ecs.EntityID]int // living units per player squad before the encounter

	// LastEncounterResult holds the outcome of the most recent encounter for GUI display.
	// Read by RaidMode when entering after combat to build the summary panel.
	LastEncounterResult *RaidEncounterResult
}

// NewRaidRunner creates a new RaidRunner and registers it as the post-combat
// listener. The registration lasts for the runner's lifetime: every combat type
// reports through this one callback, and the runner ignores battles it did not
// start, so nothing needs to re-register between raids.
func NewRaidRunner(manager *common.EntityManager, encounterService *encounter.EncounterService) *RaidRunner {
	rr := &RaidRunner{
		manager:          manager,
		encounterService: encounterService,
	}

	encounterService.SetPostCombatCallback(func(reason combatlifecycle.CombatExitReason, result *combatlifecycle.EncounterOutcome, resolution *combatlifecycle.ResolutionResult) {
		if !rr.encounterInProgress {
			return
		}
		rr.resolveEncounter(result, resolution)
	})

	return rr
}

// IsActive returns true if a raid exists (in progress or retreated from).
func (rr *RaidRunner) IsActive() bool {
	return GetRaidState(rr.manager) != nil
}

// StartRaid generates the garrison, initializes the raid state and enters floor 1.
func (rr *RaidRunner) StartRaid(commanderID ecs.EntityID, playerEntityID ecs.EntityID, playerSquadIDs []ecs.EntityID, floorCount int) error {
	if rr.IsActive() {
		return fmt.Errorf("raid already in progress")
	}

	if len(playerSquadIDs) == 0 {
		return fmt.Errorf("no player squads provided")
	}

	maxSquads := MaxPlayerSquads()
	if len(playerSquadIDs) > maxSquads {
		return fmt.Errorf("too many squads: %d (max %d)", len(playerSquadIDs), maxSquads)
	}

	rr.clearEncounterScratch()
	rr.LastEncounterResult = nil

	GenerateGarrison(rr.manager, floorCount, commanderID, playerEntityID, playerSquadIDs)

	return rr.enterFloor(1)
}

// StartDefaultRaid starts a raid with the player's first commander and as many of
// that commander's squads as a raid allows, on the default number of floors.
func (rr *RaidRunner) StartDefaultRaid(playerEntityID ecs.EntityID) error {
	roster := commander.GetPlayerCommanderRoster(playerEntityID, rr.manager)
	if roster == nil || len(roster.CommanderIDs) == 0 {
		return fmt.Errorf("no commanders available")
	}
	commanderID := roster.CommanderIDs[0]

	squadRoster := rstr.GetPlayerSquadRoster(commanderID, rr.manager)
	if squadRoster == nil || len(squadRoster.OwnedSquads) == 0 {
		return fmt.Errorf("no squads available")
	}

	raidSquads := squadRoster.OwnedSquads
	if maxSquads := MaxPlayerSquads(); len(raidSquads) > maxSquads {
		raidSquads = raidSquads[:maxSquads]
	}

	return rr.StartRaid(commanderID, playerEntityID, raidSquads, DefaultFloorCount())
}

// Resume makes a retreated raid active again. It is a no-op for a raid that is
// already active. If the current floor's stairs are already taken (a raid saved
// before stairs advanced the floor immediately), it finishes that step now.
func (rr *RaidRunner) Resume() error {
	raidState := GetRaidState(rr.manager)
	if raidState == nil {
		return fmt.Errorf("no active raid")
	}

	if raidState.Status == RaidRetreated {
		raidState.Status = RaidActive
	}

	if IsFloorComplete(rr.manager, raidState.CurrentFloor) {
		_, err := rr.advanceFloor(raidState)
		return err
	}
	return nil
}

// Retreat leaves the raid without ending it. State is preserved so the player
// can come back with Resume.
func (rr *RaidRunner) Retreat() error {
	raidState := GetRaidState(rr.manager)
	if raidState == nil {
		return fmt.Errorf("no active raid")
	}

	raidState.Status = RaidRetreated
	return nil
}

// SelectRoom is the one entry point for choosing a room on the current floor. It
// validates the choice for every room kind and resolves non-combat rooms on the
// spot: a rest room heals and is cleared; stairs advance to the next floor, or
// win the raid on the final floor. For a combat room it changes nothing and
// returns RoomNeedsDeployment.
func (rr *RaidRunner) SelectRoom(nodeID int) (RoomOutcome, error) {
	raidState, room, err := rr.selectableRoom(nodeID)
	if err != nil {
		return RoomNeedsDeployment, err
	}

	switch room.RoomType {
	case garrisongen.GarrisonRoomRestRoom:
		if RaidConfig != nil {
			for _, squadID := range raidState.PlayerSquadIDs {
				combatlifecycle.ApplyHPRecovery(rr.manager, squadID, RaidConfig.Recovery.RestRoomHPPercent)
			}
		}
		MarkRoomCleared(rr.manager, room.NodeID, room.FloorNumber)
		return RoomRested, nil

	case garrisongen.GarrisonRoomStairs:
		MarkRoomCleared(rr.manager, room.NodeID, room.FloorNumber)
		return rr.advanceFloor(raidState)
	}

	return RoomNeedsDeployment, nil
}

// StartRoomEncounter sets up combat for a garrison room and transitions to combat
// mode. If no deployment has been chosen, the strongest living squads are
// deployed automatically.
func (rr *RaidRunner) StartRoomEncounter(nodeID int) error {
	raidState, room, err := rr.selectableRoom(nodeID)
	if err != nil {
		return err
	}

	if len(room.GarrisonSquadIDs) == 0 {
		return fmt.Errorf("room %d has no garrison squads", nodeID)
	}

	deployment := GetDeployment(rr.manager)
	if deployment == nil || len(deployment.DeployedSquadIDs) == 0 {
		if deployment, err = AutoDeploy(rr.manager); err != nil {
			return fmt.Errorf("deploy failed: %w", err)
		}
	}

	// Snapshot alive counts for the post-encounter summary
	rr.preCombatAliveCounts = make(map[ecs.EntityID]int)
	for _, squadID := range raidState.PlayerSquadIDs {
		rr.preCombatAliveCounts[squadID] = squadcore.CountLivingUnitsInSquad(rr.manager, squadID)
	}
	rr.currentRoomNodeID = nodeID
	rr.LastEncounterResult = nil

	// Use unified combat start pipeline
	starter := &RaidCombatStarter{
		RaidEntityID:     raidEntityID(rr.manager),
		GarrisonSquadIDs: room.GarrisonSquadIDs,
		DeployedSquadIDs: deployment.DeployedSquadIDs,
		CombatPos:        CombatPosition(),
		CommanderID:      raidState.CommanderID,
		RoomNodeID:       nodeID,
	}
	if err := combatlifecycle.ExecuteCombatStart(rr.encounterService, rr.manager, starter); err != nil {
		rr.clearEncounterScratch()
		return err
	}
	rr.encounterInProgress = true
	return nil
}

// selectableRoom returns the active raid and a room on its current floor that the
// player may enter now.
func (rr *RaidRunner) selectableRoom(nodeID int) (*RaidStateData, *RoomData, error) {
	raidState := GetRaidState(rr.manager)
	if raidState == nil {
		return nil, nil, fmt.Errorf("no active raid")
	}
	if raidState.Status != RaidActive {
		return nil, nil, fmt.Errorf("raid is not active")
	}

	room := GetRoomData(rr.manager, nodeID, raidState.CurrentFloor)
	if room == nil {
		return nil, nil, fmt.Errorf("room %d not found on floor %d", nodeID, raidState.CurrentFloor)
	}
	if !room.IsAccessible {
		return nil, nil, fmt.Errorf("room %d is not accessible", nodeID)
	}
	if room.IsCleared {
		return nil, nil, fmt.Errorf("room %d is already cleared", nodeID)
	}
	return raidState, room, nil
}

// resolveEncounter is the post-combat step for a room encounter the runner
// started. The standard resolution pipeline has already run: on a win the room is
// cleared and its reward granted. This applies recovery and alert, decides
// whether the raid goes on, and records the result for the summary screen.
func (rr *RaidRunner) resolveEncounter(outcome *combatlifecycle.EncounterOutcome, resolution *combatlifecycle.ResolutionResult) {
	defer rr.clearEncounterScratch()

	raidState := GetRaidState(rr.manager)
	if raidState == nil {
		return
	}

	result := &RaidEncounterResult{
		RoomName:      fmt.Sprintf("Room %d", rr.currentRoomNodeID),
		RoomType:      "unknown",
		PlayerVictory: outcome != nil && outcome.IsPlayerVictory,
		RaidStatus:    RaidActive,
	}
	if room := GetRoomData(rr.manager, rr.currentRoomNodeID, raidState.CurrentFloor); room != nil {
		result.RoomType = room.RoomType
	}
	if resolution != nil {
		result.RewardText = resolution.RewardText
	}
	for _, squadID := range raidState.PlayerSquadIDs {
		if pre, ok := rr.preCombatAliveCounts[squadID]; ok {
			if post := squadcore.CountLivingUnitsInSquad(rr.manager, squadID); pre > post {
				result.UnitsLost += pre - post
			}
		}
	}

	// Hold the alert component before anything below can end the raid and dispose
	// it: the summary reports the level after this encounter.
	alertData := GetAlertData(rr.manager, raidState.CurrentFloor)

	switch {
	case !result.PlayerVictory:
		// Losing a room loses the raid.
		result.RaidStatus = RaidDefeat
	case allPlayerSquadsDestroyed(rr.manager, raidState):
		result.RaidStatus = RaidDefeat
	default:
		ApplyPostEncounterRecovery(rr.manager, raidState)
		IncrementAlert(rr.manager, raidState.CurrentFloor)
	}

	if alertData != nil {
		result.AlertLevel = alertData.CurrentLevel
	}
	if result.RaidStatus != RaidActive {
		rr.endRaid(result.RaidStatus)
	}

	rr.LastEncounterResult = result
}

// advanceFloor moves the raid past the current floor: on to the next one with
// between-floor recovery, or to victory if that was the final floor.
func (rr *RaidRunner) advanceFloor(raidState *RaidStateData) (RoomOutcome, error) {
	nextFloor := raidState.CurrentFloor + 1
	if nextFloor > raidState.TotalFloors {
		rr.endRaid(RaidVictory)
		return RoomRaidWon, nil
	}

	ApplyBetweenFloorRecovery(rr.manager, raidState)

	if err := rr.enterFloor(nextFloor); err != nil {
		return RoomFloorAdvanced, err
	}
	return RoomFloorAdvanced, nil
}

// enterFloor makes floorNumber the current floor.
func (rr *RaidRunner) enterFloor(floorNumber int) error {
	raidState := GetRaidState(rr.manager)
	if raidState == nil {
		return fmt.Errorf("no active raid")
	}

	if floorNumber < 1 || floorNumber > raidState.TotalFloors {
		return fmt.Errorf("invalid floor number: %d (total: %d)", floorNumber, raidState.TotalFloors)
	}

	if GetFloorState(rr.manager, floorNumber) == nil {
		return fmt.Errorf("floor state not found for floor %d", floorNumber)
	}

	raidState.CurrentFloor = floorNumber
	return nil
}

// endRaid is the one place a raid ends, for victory and for defeat. It records
// the final status and disposes every entity the garrison generation created.
// Retreat does not come here: it keeps the raid so Resume can pick it up.
func (rr *RaidRunner) endRaid(status RaidStatus) {
	if raidState := GetRaidState(rr.manager); raidState != nil {
		raidState.Status = status
	}

	DisposeRaidEntities(rr.manager)
	rr.clearEncounterScratch()
}

func (rr *RaidRunner) clearEncounterScratch() {
	rr.encounterInProgress = false
	rr.currentRoomNodeID = 0
	rr.preCombatAliveCounts = nil
}

// allPlayerSquadsDestroyed reports whether the raid has no living player squad left.
func allPlayerSquadsDestroyed(manager *common.EntityManager, raidState *RaidStateData) bool {
	for _, squadID := range raidState.PlayerSquadIDs {
		if !squadcore.IsSquadDestroyed(squadID, manager) {
			return false
		}
	}
	return true
}

// raidEntityID returns the raid state entity's ID, or 0 if no raid exists.
func raidEntityID(manager *common.EntityManager) ecs.EntityID {
	for _, result := range manager.World.Query(RaidStateTag) {
		return result.Entity.GetID()
	}
	return 0
}
