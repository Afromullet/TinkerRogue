package garrison

import (
	"os"
	"testing"

	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/ids"
	"game_main/campaign/overworld/node"
	"game_main/core/common"
	"game_main/core/coords"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"
	"game_main/templates"
	testfx "game_main/testing"

	"github.com/bytearena/ecs"
)

func TestMain(m *testing.M) {
	testfx.UseRealAssets()
	if err := templates.ReadGameData(); err != nil {
		panic(err)
	}
	if err := unitdefs.InitUnitTemplatesFromJSON(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func newPlayerTown(t *testing.T, manager *common.EntityManager) *ecs.Entity {
	t.Helper()
	nodeID, err := node.CreateNode(manager, node.CreateNodeParams{
		Position:   coords.LogicalPosition{X: 5, Y: 5},
		NodeTypeID: ids.NodeTypeTown,
		OwnerID:    ids.OwnerPlayer,
	})
	if err != nil {
		t.Fatalf("CreateNode: %v", err)
	}
	return manager.FindEntityByID(nodeID)
}

// newOwnedSquad creates a squad and puts it in a roster, as a player squad is.
func newOwnedSquad(t *testing.T, manager *common.EntityManager, roster *rstr.SquadRoster, name string) ecs.EntityID {
	t.Helper()
	squadID := squadcore.CreateSquad(manager, squadcore.SquadSpec{Name: name, Units: generateGarrisonUnits(core.FactionBandits, 1)})
	if squadID == 0 {
		t.Fatal("CreateSquad failed")
	}
	if err := roster.AddSquad(squadID); err != nil {
		t.Fatal(err)
	}
	return squadID
}

func garrisonedAt(manager *common.EntityManager, squadID ecs.EntityID) ecs.EntityID {
	return common.GetComponentTypeByID[*squadcore.SquadData](manager, squadID, squadcore.SquadComponent).GarrisonedAtNodeID
}

// The squad's own component is the only record of a garrison.
func TestAssignAndRemove_AreSeenThroughTheSquad(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	town := newPlayerTown(t, manager)
	owner := manager.World.NewEntity()
	roster := rstr.NewSquadRoster(5)
	owner.AddComponent(rstr.SquadRosterComponent, roster)

	first := newOwnedSquad(t, manager, roster, "First")
	second := newOwnedSquad(t, manager, roster, "Second")

	for _, squadID := range []ecs.EntityID{first, second} {
		if err := AssignSquadToNode(manager, squadID, town.GetID()); err != nil {
			t.Fatalf("AssignSquadToNode: %v", err)
		}
	}
	if err := AssignSquadToNode(manager, first, town.GetID()); err == nil {
		t.Error("assigning an already garrisoned squad succeeded")
	}
	if got := SquadsAtNode(manager, town.GetID()); len(got) != 2 {
		t.Fatalf("squads at node = %v, want two", got)
	}
	if available := GetAvailableSquadsForGarrison(manager, owner.GetID()); len(available) != 0 {
		t.Errorf("available squads = %v, want none while both are garrisoned", available)
	}

	if err := RemoveSquadFromNode(manager, first, town.GetID()); err != nil {
		t.Fatalf("RemoveSquadFromNode: %v", err)
	}
	if err := RemoveSquadFromNode(manager, first, town.GetID()); err == nil {
		t.Error("removing a squad that is not garrisoned there succeeded")
	}
	if got := SquadsAtNode(manager, town.GetID()); len(got) != 1 || got[0] != second {
		t.Errorf("squads at node after removal = %v, want only %d", got, second)
	}

	// A squad that stops existing stops being part of the garrison
	squadcore.DisposeSquadAndUnits(second, manager)
	if IsNodeGarrisoned(manager, town.GetID()) {
		t.Error("node still garrisoned after its last squad was disposed")
	}
}

// When a node is captured, surviving player squads are free again (bug L13).
func TestTransferNodeOwnership_ReleasesSurvivingSquads(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	town := newPlayerTown(t, manager)
	owner := manager.World.NewEntity()
	roster := rstr.NewSquadRoster(5)
	owner.AddComponent(rstr.SquadRosterComponent, roster)
	survivor := newOwnedSquad(t, manager, roster, "Survivor")

	if err := AssignSquadToNode(manager, survivor, town.GetID()); err != nil {
		t.Fatalf("AssignSquadToNode: %v", err)
	}
	if err := TransferNodeOwnership(manager, town.GetID(), core.OwnerIDFromFaction(core.FactionBandits)); err != nil {
		t.Fatalf("TransferNodeOwnership: %v", err)
	}

	if manager.FindEntityByID(survivor) == nil {
		t.Fatal("the player's squad was disposed with the node's garrison")
	}
	if got := garrisonedAt(manager, survivor); got != 0 {
		t.Errorf("survivor still garrisoned at node %d after the node was captured", got)
	}
	if available := GetAvailableSquadsForGarrison(manager, owner.GetID()); len(available) != 1 {
		t.Errorf("available squads = %v, want the survivor", available)
	}
}

// An NPC garrison exists only for its node and goes with it.
func TestReleaseGarrison_DisposesNPCSquads(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	town := newPlayerTown(t, manager)

	if err := CreateNPCGarrison(manager, town, core.FactionBandits, 10); err != nil {
		t.Fatalf("CreateNPCGarrison: %v", err)
	}
	squads := SquadsAtNode(manager, town.GetID())
	if len(squads) != 1 {
		t.Fatalf("NPC garrison squads = %v, want one", squads)
	}
	// A second call does not stack another garrison
	if err := CreateNPCGarrison(manager, town, core.FactionBandits, 10); err != nil {
		t.Fatal(err)
	}
	if got := SquadsAtNode(manager, town.GetID()); len(got) != 1 {
		t.Fatalf("garrison squads after a second create = %v, want one", got)
	}

	ReleaseGarrison(manager, town.GetID())

	if manager.FindEntityByID(squads[0]) != nil {
		t.Error("NPC garrison squad still exists after its garrison was released")
	}
	if IsNodeGarrisoned(manager, town.GetID()) {
		t.Error("node still garrisoned after release")
	}
}
