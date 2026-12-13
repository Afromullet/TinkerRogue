package raid

// Headless tests for raid progression. They drive RaidRunner the way the raid
// screen does (select a room, start its encounter, end the battle through the
// encounter service) with no GUI, and cover the end-of-raid paths that used to be
// split between the resolver, a callback guard, the runner and RaidMode.

import (
	"testing"

	"game_main/core/common"
	"game_main/core/coords"
	"game_main/mind/combatlifecycle"
	"game_main/mind/encounter"
	"game_main/tactical/combat/combatservices"
	"game_main/tactical/squads/squadcore"
	testfx "game_main/testing"
	"game_main/world/garrisongen"

	"github.com/bytearena/ecs"
)

// fakeModes stands in for the GUI mode coordinator.
type fakeModes struct{ pos coords.LogicalPosition }

func (f *fakeModes) ResetTacticalState()                        {}
func (f *fakeModes) EnterCombatMode() error                     { return nil }
func (f *fakeModes) GetPlayerEntityID() ecs.EntityID            { return 0 }
func (f *fakeModes) GetPlayerPosition() *coords.LogicalPosition { return &f.pos }

type raidFixture struct {
	manager     *common.EntityManager
	encounters  *encounter.EncounterService
	combat      *combatservices.CombatService
	runner      *RaidRunner
	playerSquad ecs.EntityID
}

// livingSquad creates a squad whose units have health, so it is not "destroyed".
func livingSquad(manager *common.EntityManager, name string, pos coords.LogicalPosition, units int) ecs.EntityID {
	squadID, unitIDs := newTestSquad(manager, name, pos, units)
	for _, unitID := range unitIDs {
		manager.FindEntityByID(unitID).AddComponent(common.AttributeComponent, &common.Attributes{
			Strength: 10, MovementSpeed: 3, AttackRange: 1, CurrentHealth: 30, CanAct: true,
		})
	}
	return squadID
}

func addRoom(manager *common.EntityManager, floor, nodeID int, roomType string, accessible bool, parents, children []int, garrison ...ecs.EntityID) {
	manager.World.NewEntity().AddComponent(RoomDataComponent, &RoomData{
		NodeID: nodeID, RoomType: roomType, FloorNumber: floor,
		IsAccessible: accessible, ParentNodeIDs: parents, ChildNodeIDs: children,
		GarrisonSquadIDs: garrison,
	})
}

func garrisonSquad(manager *common.EntityManager, floor, nodeID int) ecs.EntityID {
	id := livingSquad(manager, "Garrison", coords.LogicalPosition{X: 30 + floor, Y: 30 + nodeID}, 2)
	markAsGarrison(manager, id, floor, nodeID, false)
	return id
}

// buildTwoFloorRaid lays out:
//
//	floor 1: [0 guard post] -> [1 stairs]
//	floor 2: [0 rest room]  -> [1 barracks] -> [2 stairs]
func buildTwoFloorRaid(manager *common.EntityManager, playerSquad ecs.EntityID) {
	manager.World.NewEntity().AddComponent(RaidStateComponent, &RaidStateData{
		CurrentFloor: 1, TotalFloors: 2, Status: RaidActive,
		PlayerSquadIDs: []ecs.EntityID{playerSquad},
	})
	for floor := 1; floor <= 2; floor++ {
		manager.World.NewEntity().AddComponent(FloorStateComponent, &FloorStateData{FloorNumber: floor})
		manager.World.NewEntity().AddComponent(AlertDataComponent, &AlertData{FloorNumber: floor})
	}

	addRoom(manager, 1, 0, garrisongen.GarrisonRoomGuardPost, true, nil, []int{1}, garrisonSquad(manager, 1, 0))
	addRoom(manager, 1, 1, garrisongen.GarrisonRoomStairs, false, []int{0}, nil)

	addRoom(manager, 2, 0, garrisongen.GarrisonRoomRestRoom, true, nil, []int{1})
	addRoom(manager, 2, 1, garrisongen.GarrisonRoomBarracks, false, []int{0}, []int{2}, garrisonSquad(manager, 2, 1))
	addRoom(manager, 2, 2, garrisongen.GarrisonRoomStairs, false, []int{1}, nil)
}

func newRaidFixture(t *testing.T) *raidFixture {
	t.Helper()
	manager := testfx.NewTestEntityManager()
	encounters := encounter.NewEncounterService(manager, &fakeModes{})
	f := &raidFixture{
		manager:     manager,
		encounters:  encounters,
		combat:      combatservices.NewCombatService(manager),
		runner:      NewRaidRunner(manager, encounters),
		playerSquad: livingSquad(manager, "Player Squad", coords.LogicalPosition{X: 1, Y: 1}, 2),
	}
	buildTwoFloorRaid(manager, f.playerSquad)
	return f
}

// fight selects a combat room, starts its encounter and ends the battle.
func (f *raidFixture) fight(t *testing.T, nodeID int, playerWins bool) {
	t.Helper()
	outcome, err := f.runner.SelectRoom(nodeID)
	if err != nil {
		t.Fatalf("SelectRoom(%d): %v", nodeID, err)
	}
	if outcome != RoomNeedsDeployment {
		t.Fatalf("SelectRoom(%d) = %v, want RoomNeedsDeployment", nodeID, outcome)
	}
	if err := f.runner.StartRoomEncounter(nodeID); err != nil {
		t.Fatalf("StartRoomEncounter(%d): %v", nodeID, err)
	}
	f.encounters.ExitCombat(
		combatlifecycle.DetermineExitReason(playerWins),
		&combatlifecycle.EncounterOutcome{IsPlayerVictory: playerWins},
		f.combat)
}

func (f *raidFixture) selectRoom(t *testing.T, nodeID int, want RoomOutcome) {
	t.Helper()
	got, err := f.runner.SelectRoom(nodeID)
	if err != nil {
		t.Fatalf("SelectRoom(%d): %v", nodeID, err)
	}
	if got != want {
		t.Fatalf("SelectRoom(%d) = %v, want %v", nodeID, got, want)
	}
}

func TestRaid_WinningARoomClearsItAndTheRaidGoesOn(t *testing.T) {
	f := newRaidFixture(t)
	f.fight(t, 0, true)

	if !f.runner.IsActive() {
		t.Fatal("raid ended after winning a room")
	}
	result := f.runner.LastEncounterResult
	if result == nil {
		t.Fatal("no encounter result recorded")
	}
	if !result.PlayerVictory || result.RaidStatus != RaidActive {
		t.Errorf("result = %+v, want a victory with the raid still active", *result)
	}
	if result.RoomType != garrisongen.GarrisonRoomGuardPost {
		t.Errorf("result room type = %q", result.RoomType)
	}
	if room := GetRoomData(f.manager, 0, 1); !room.IsCleared {
		t.Error("won room is not cleared")
	}
	if stairs := GetRoomData(f.manager, 1, 1); !stairs.IsAccessible {
		t.Error("stairs did not become accessible after the room before them was cleared")
	}
	if alert := GetAlertData(f.manager, 1); alert.EncounterCount != 1 {
		t.Errorf("alert encounter count = %d, want 1", alert.EncounterCount)
	}
	if f.encounters.GetCurrentEncounterID() != 0 {
		t.Error("encounter still active after the battle")
	}
}

// Bug L1: a lost room used to leave the raid half-alive, because the resolver set
// the defeat status before a callback that only ran for active raids.
func TestRaid_LosingARoomEndsTheRaid(t *testing.T) {
	f := newRaidFixture(t)
	f.fight(t, 0, false)

	if f.runner.IsActive() {
		t.Error("raid still active after a defeat")
	}
	assertNoRaidTagsRemain(t, f.manager)
	if f.manager.FindEntityByID(f.playerSquad) == nil {
		t.Error("player squad was disposed with the raid")
	}

	result := f.runner.LastEncounterResult
	if result == nil {
		t.Fatal("no encounter result recorded for the defeat")
	}
	if result.PlayerVictory || result.RaidStatus != RaidDefeat {
		t.Errorf("result = %+v, want a defeat that ended the raid", *result)
	}
}

func TestRaid_StairsAdvanceToTheNextFloor(t *testing.T) {
	f := newRaidFixture(t)
	f.fight(t, 0, true)
	f.selectRoom(t, 1, RoomFloorAdvanced)

	state := GetRaidState(f.manager)
	if state == nil || state.CurrentFloor != 2 || state.Status != RaidActive {
		t.Fatalf("raid state after stairs = %+v, want floor 2 and active", state)
	}
}

func TestRaid_RestRoomIsResolvedBySelectingIt(t *testing.T) {
	f := newRaidFixture(t)
	f.fight(t, 0, true)
	f.selectRoom(t, 1, RoomFloorAdvanced)
	f.selectRoom(t, 0, RoomRested)

	if room := GetRoomData(f.manager, 0, 2); !room.IsCleared {
		t.Error("rest room is not cleared after use")
	}
	if next := GetRoomData(f.manager, 1, 2); !next.IsAccessible {
		t.Error("room after the rest room did not become accessible")
	}
}

// Bug L2: taking the final floor's stairs used to leave the raid running.
func TestRaid_FinalFloorStairsWinTheRaid(t *testing.T) {
	f := newRaidFixture(t)
	f.fight(t, 0, true)
	f.selectRoom(t, 1, RoomFloorAdvanced)
	f.selectRoom(t, 0, RoomRested)
	f.fight(t, 1, true)
	f.selectRoom(t, 2, RoomRaidWon)

	if f.runner.IsActive() {
		t.Error("raid still active after the final floor's stairs")
	}
	assertNoRaidTagsRemain(t, f.manager)
	if f.manager.FindEntityByID(f.playerSquad) == nil {
		t.Error("player squad was disposed with the raid")
	}
}

// Bug L3: the post-combat callback used to be cleared when a raid finished and
// never registered again, so a second raid in the session went unprocessed.
func TestRaid_SecondRaidInOneSessionIsProcessed(t *testing.T) {
	f := newRaidFixture(t)
	f.fight(t, 0, false) // first raid ends in defeat
	if f.runner.IsActive() {
		t.Fatal("test setup: first raid should be over")
	}

	buildTwoFloorRaid(f.manager, f.playerSquad)
	f.runner.LastEncounterResult = nil
	f.fight(t, 0, true)

	result := f.runner.LastEncounterResult
	if result == nil {
		t.Fatal("second raid's battle was not processed")
	}
	if !result.PlayerVictory || result.RaidStatus != RaidActive {
		t.Errorf("result = %+v", *result)
	}
	if alert := GetAlertData(f.manager, 1); alert.EncounterCount != 1 {
		t.Errorf("alert encounter count in the second raid = %d, want 1", alert.EncounterCount)
	}
}

// Every combat type reports through the same callback; a battle the runner did
// not start must not be treated as a raid room.
func TestRaid_OtherBattlesAreIgnored(t *testing.T) {
	f := newRaidFixture(t)
	if err := f.runner.Retreat(); err != nil {
		t.Fatalf("Retreat: %v", err)
	}

	setup := &combatlifecycle.CombatSetup{Type: combatlifecycle.CombatTypeOverworld}
	if err := f.encounters.TransitionToCombat(setup); err != nil {
		t.Fatalf("TransitionToCombat: %v", err)
	}
	f.encounters.ExitCombat(combatlifecycle.ExitDefeat, &combatlifecycle.EncounterOutcome{}, nil)

	if f.runner.LastEncounterResult != nil {
		t.Errorf("an overworld battle produced a raid result: %+v", *f.runner.LastEncounterResult)
	}
	state := GetRaidState(f.manager)
	if state == nil || state.Status != RaidRetreated {
		t.Errorf("raid state changed by an unrelated battle: %+v", state)
	}
	if alert := GetAlertData(f.manager, 1); alert.EncounterCount != 0 {
		t.Errorf("alert encounter count = %d, want 0", alert.EncounterCount)
	}
}

func TestRaid_SelectRoomValidatesEveryRoomKind(t *testing.T) {
	f := newRaidFixture(t)

	if _, err := f.runner.SelectRoom(1); err == nil {
		t.Error("selected the stairs before the room in front of them was cleared")
	}
	if _, err := f.runner.SelectRoom(99); err == nil {
		t.Error("selected a room that does not exist")
	}
	if err := f.runner.StartRoomEncounter(1); err == nil {
		t.Error("started an encounter in an inaccessible room")
	}

	f.fight(t, 0, true)
	if _, err := f.runner.SelectRoom(0); err == nil {
		t.Error("selected a room that is already cleared")
	}
}

func TestRaid_RetreatAndResume(t *testing.T) {
	f := newRaidFixture(t)
	if err := f.runner.Retreat(); err != nil {
		t.Fatalf("Retreat: %v", err)
	}
	if !f.runner.IsActive() {
		t.Error("retreating ended the raid")
	}
	if _, err := f.runner.SelectRoom(0); err == nil {
		t.Error("selected a room in a raid the player has retreated from")
	}

	if err := f.runner.Resume(); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if state := GetRaidState(f.manager); state.Status != RaidActive {
		t.Errorf("status after Resume = %v, want active", state.Status)
	}
	f.fight(t, 0, true)
	if f.runner.LastEncounterResult == nil {
		t.Error("battle after Resume was not processed")
	}
}

// A raid saved while standing on cleared stairs (possible before stairs advanced
// the floor immediately) is moved on when it is resumed.
func TestRaid_ResumeFinishesStairsAlreadyTaken(t *testing.T) {
	f := newRaidFixture(t)
	MarkRoomCleared(f.manager, 0, 1)
	MarkRoomCleared(f.manager, 1, 1)

	if err := f.runner.Resume(); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if state := GetRaidState(f.manager); state == nil || state.CurrentFloor != 2 {
		t.Errorf("raid state = %+v, want floor 2", state)
	}
}

func TestRaid_StartRoomEncounterDeploysAutomatically(t *testing.T) {
	f := newRaidFixture(t)
	if GetDeployment(f.manager) != nil {
		t.Fatal("test setup: no deployment should exist yet")
	}

	if err := f.runner.StartRoomEncounter(0); err != nil {
		t.Fatalf("StartRoomEncounter: %v", err)
	}
	deployment := GetDeployment(f.manager)
	if deployment == nil || len(deployment.DeployedSquadIDs) != 1 || deployment.DeployedSquadIDs[0] != f.playerSquad {
		t.Errorf("deployment = %+v, want the player squad deployed", deployment)
	}
	squadData := common.GetComponentTypeByID[*squadcore.SquadData](f.manager, f.playerSquad, squadcore.SquadComponent)
	if squadData == nil || !squadData.IsDeployed {
		t.Error("deployed squad is not marked deployed")
	}
}

func TestRaid_StartRaidRefusesASecondRaid(t *testing.T) {
	f := newRaidFixture(t)
	if err := f.runner.StartRaid(0, 0, []ecs.EntityID{f.playerSquad}, 1); err == nil {
		t.Error("started a raid while one already exists")
	}
}
