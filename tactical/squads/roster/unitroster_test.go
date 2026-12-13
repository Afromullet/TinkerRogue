package roster

import (
	"testing"

	"game_main/core/common"
	"game_main/tactical/squads/squadcore"
	testfx "game_main/testing"

	"github.com/bytearena/ecs"
)

func newUnit(manager *common.EntityManager, unitType string) ecs.EntityID {
	unit := manager.World.NewEntity()
	unit.AddComponent(squadcore.UnitTypeComponent, &squadcore.UnitTypeData{UnitType: unitType})
	unit.AddComponent(common.NameComponent, &common.Name{NameStr: unitType + " unit"})
	return unit.GetID()
}

func newSquad(manager *common.EntityManager, unitIDs ...ecs.EntityID) ecs.EntityID {
	squad := manager.World.NewEntity()
	squadID := squad.GetID()
	squad.AddComponent(squadcore.SquadComponent, &squadcore.SquadData{SquadID: squadID, Name: "Squad"})
	for _, unitID := range unitIDs {
		manager.FindEntityByID(unitID).AddComponent(squadcore.SquadMemberComponent, &squadcore.SquadMemberData{SquadID: squadID})
	}
	return squadID
}

func TestUnitRoster_OwnershipAndCapacity(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	roster := NewUnitRoster(2)
	a, b, c := newUnit(manager, "Warrior"), newUnit(manager, "Mage"), newUnit(manager, "Warrior")

	if err := roster.AddUnit(a); err != nil {
		t.Fatalf("AddUnit: %v", err)
	}
	if err := roster.AddUnit(a); err == nil {
		t.Error("added the same unit twice")
	}
	if err := roster.AddUnit(b); err != nil {
		t.Fatalf("AddUnit: %v", err)
	}
	if roster.CanAddUnit() {
		t.Error("CanAddUnit is true for a full roster")
	}
	if err := roster.AddUnit(c); err == nil {
		t.Error("added a unit to a full roster")
	}
	if current, max := roster.GetUnitCount(); current != 2 || max != 2 {
		t.Errorf("count = %d/%d, want 2/2", current, max)
	}

	if !roster.RemoveUnit(a) {
		t.Error("RemoveUnit failed for an owned unit")
	}
	if roster.RemoveUnit(a) {
		t.Error("RemoveUnit succeeded for a unit that is not owned")
	}
	if roster.Owns(a) || !roster.Owns(b) {
		t.Errorf("ownership after removal is wrong: %v", roster.UnitIDs)
	}
}

// Type and availability are read from the units, so they follow squad membership
// with nothing telling the roster.
func TestUnitRoster_CountsFollowTheECS(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	roster := NewUnitRoster(10)
	w1, w2, m1 := newUnit(manager, "Warrior"), newUnit(manager, "Warrior"), newUnit(manager, "Mage")
	for _, id := range []ecs.EntityID{w1, w2, m1} {
		if err := roster.AddUnit(id); err != nil {
			t.Fatal(err)
		}
	}

	if owned, available := roster.CountByType("Warrior", manager); owned != 2 || available != 2 {
		t.Errorf("warriors = %d owned, %d available; want 2, 2", owned, available)
	}

	newSquad(manager, w1)
	if owned, available := roster.CountByType("Warrior", manager); owned != 2 || available != 1 {
		t.Errorf("after one joins a squad: %d owned, %d available; want 2, 1", owned, available)
	}

	details := roster.GetAvailableUnitDetails(manager)
	if len(details) != 2 || details[0].ID != w2 || details[1].ID != m1 {
		t.Errorf("available units = %+v, want [w2, m1] in roster order", details)
	}
	if details[0].TemplateName != "Warrior" || details[1].TemplateName != "Mage" {
		t.Errorf("unit types in details = %q, %q", details[0].TemplateName, details[1].TemplateName)
	}

	// Leaving the squad makes it available again
	manager.FindEntityByID(w1).RemoveComponent(squadcore.SquadMemberComponent)
	if _, available := roster.CountByType("Warrior", manager); available != 2 {
		t.Errorf("after leaving the squad: %d available, want 2", available)
	}

	if owned, available := roster.CountByType("Knight", manager); owned != 0 || available != 0 {
		t.Errorf("unknown type = %d, %d; want 0, 0", owned, available)
	}
}

func TestRegisterSquadUnitsInRoster_AddsOnlyUnownedUnits(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	roster := NewUnitRoster(10)
	a, b := newUnit(manager, "Warrior"), newUnit(manager, "Mage")
	squadID := newSquad(manager, a, b)
	if err := roster.AddUnit(a); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ { // idempotent
		if err := RegisterSquadUnitsInRoster(roster, squadID, manager); err != nil {
			t.Fatalf("RegisterSquadUnitsInRoster: %v", err)
		}
	}
	if len(roster.UnitIDs) != 2 || !roster.Owns(a) || !roster.Owns(b) {
		t.Errorf("roster = %v, want both squad units exactly once", roster.UnitIDs)
	}
}

// Bug R1: units and squads disposed by combat used to stay in the rosters, taking
// up capacity and showing as ghost entries.
func TestPruneDisposed_DropsDeadUnitsAndSquads(t *testing.T) {
	manager := testfx.NewTestEntityManager()

	player := manager.World.NewEntity()
	units := NewUnitRoster(3)
	player.AddComponent(UnitRosterComponent, units)
	alive, dead, spare := newUnit(manager, "Warrior"), newUnit(manager, "Warrior"), newUnit(manager, "Mage")
	for _, id := range []ecs.EntityID{alive, dead, spare} {
		if err := units.AddUnit(id); err != nil {
			t.Fatal(err)
		}
	}

	commanderEntity := manager.World.NewEntity()
	squads := NewSquadRoster(2)
	commanderEntity.AddComponent(SquadRosterComponent, squads)
	livingSquad, destroyedSquad := newSquad(manager, alive), newSquad(manager, dead)
	for _, id := range []ecs.EntityID{livingSquad, destroyedSquad} {
		if err := squads.AddSquad(id); err != nil {
			t.Fatal(err)
		}
	}

	if units.CanAddUnit() || squads.CanAddSquad() {
		t.Fatal("test setup: both rosters should be full")
	}

	squadcore.DisposeSquadAndUnits(destroyedSquad, manager)

	if got := PruneDisposed(manager); got != 2 {
		t.Errorf("PruneDisposed dropped %d IDs, want 2 (one unit, one squad)", got)
	}
	if units.Owns(dead) || !units.Owns(alive) || !units.Owns(spare) {
		t.Errorf("unit roster = %v, want the dead unit gone and the others kept", units.UnitIDs)
	}
	if len(squads.OwnedSquads) != 1 || squads.OwnedSquads[0] != livingSquad {
		t.Errorf("squad roster = %v, want only the living squad", squads.OwnedSquads)
	}
	if !units.CanAddUnit() || !squads.CanAddSquad() {
		t.Error("capacity was not freed by pruning")
	}
	if PruneDisposed(manager) != 0 {
		t.Error("a second prune dropped something")
	}
}
