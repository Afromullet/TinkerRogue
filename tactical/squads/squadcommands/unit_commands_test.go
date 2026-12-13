package squadcommands

import (
	"testing"

	"game_main/core/common"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"
	testfx "game_main/testing"

	"github.com/bytearena/ecs"
)

func benchUnit(manager *common.EntityManager, name string) ecs.EntityID {
	unit := manager.World.NewEntity()
	attrs := common.NewAttributes(5, 5, 0, 0, 1, 1)
	unit.
		AddComponent(common.NameComponent, &common.Name{NameStr: name}).
		AddComponent(common.AttributeComponent, &attrs).
		AddComponent(squadcore.UnitTypeComponent, &squadcore.UnitTypeData{UnitType: "Warrior"}).
		AddComponent(squadcore.GridPositionComponent, &squadcore.GridPositionData{CellWidth: 1, CellHeight: 1})
	return unit.GetID()
}

// Bug R3: with two available units of the same type, the command used to place
// whichever came first in the roster instead of the one the player picked.
func TestAddUnitCommand_PlacesTheChosenUnit(t *testing.T) {
	manager := testfx.NewTestEntityManager()

	player := manager.World.NewEntity()
	roster := rstr.NewUnitRoster(10)
	player.AddComponent(rstr.UnitRosterComponent, roster)
	playerID := player.GetID()

	squad := manager.World.NewEntity()
	squadID := squad.GetID()
	squad.AddComponent(squadcore.SquadComponent, &squadcore.SquadData{SquadID: squadID, Name: "Squad"})

	first, chosen := benchUnit(manager, "First Warrior"), benchUnit(manager, "Chosen Warrior")
	for _, id := range []ecs.EntityID{first, chosen} {
		if err := roster.AddUnit(id); err != nil {
			t.Fatal(err)
		}
	}

	if result := Run(NewAddUnitCommand(manager, playerID, squadID, chosen, 1, 1)); !result.Success {
		t.Fatalf("add unit: %s", result.Error)
	}

	members := squadcore.GetUnitIDsInSquad(squadID, manager)
	if len(members) != 1 || members[0] != chosen {
		t.Fatalf("squad members = %v, want only the chosen unit %d", members, chosen)
	}
	if !rstr.IsUnitAvailable(manager, first) || rstr.IsUnitAvailable(manager, chosen) {
		t.Error("availability does not match squad membership")
	}

	// A unit already in a squad cannot be added again, and a unit the player
	// does not own cannot be added at all.
	if result := Run(NewAddUnitCommand(manager, playerID, squadID, chosen, 0, 0)); result.Success {
		t.Error("added a unit that is already in a squad")
	}
	stranger := benchUnit(manager, "Stranger")
	if result := Run(NewAddUnitCommand(manager, playerID, squadID, stranger, 0, 0)); result.Success {
		t.Error("added a unit that is not in the roster")
	}

	// A removed unit returns to the bench with no roster bookkeeping. (The first
	// unit placed leads the squad and cannot be removed, so add and remove the other.)
	if result := Run(NewAddUnitCommand(manager, playerID, squadID, first, 0, 0)); !result.Success {
		t.Fatalf("add second unit: %s", result.Error)
	}
	if _, available := roster.CountByType("Warrior", manager); available != 0 {
		t.Errorf("available warriors with both in the squad = %d, want 0", available)
	}
	if result := Run(NewRemoveUnitCommand(manager, playerID, squadID, first)); !result.Success {
		t.Fatalf("remove unit: %s", result.Error)
	}
	if !rstr.IsUnitAvailable(manager, first) || !roster.Owns(first) {
		t.Error("removed unit should be owned and available")
	}
	if owned, available := roster.CountByType("Warrior", manager); owned != 2 || available != 1 {
		t.Errorf("warriors = %d owned, %d available; want 2, 1", owned, available)
	}
}
