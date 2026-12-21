package artifacts

import (
	"testing"

	"game_main/core/common"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// The inventory stores how many copies of each artifact the player owns and
// nothing else. Which squad carries a copy is recorded on the squad, and
// availability is counted from that.

func TestInventory_OwnedCountsAndCapacity(t *testing.T) {
	inv := NewArtifactInventory(3)
	if current, max := GetArtifactCount(inv); current != 0 || max != 3 {
		t.Fatalf("new inventory = %d/%d, want 0/3", current, max)
	}

	for _, id := range []string{"iron_bulwark", "iron_bulwark", "berserkers_torc"} {
		if err := AddArtifactToInventory(inv, id); err != nil {
			t.Fatalf("add %s: %v", id, err)
		}
	}
	if GetInstanceCount(inv, "iron_bulwark") != 2 || GetInstanceCount(inv, "berserkers_torc") != 1 {
		t.Errorf("owned = %v", inv.Owned)
	}
	if !OwnsArtifact(inv, "iron_bulwark") || OwnsArtifact(inv, "nothing") {
		t.Error("OwnsArtifact is wrong")
	}
	if CanAddArtifact(inv) {
		t.Error("CanAddArtifact is true for a full inventory")
	}
	if err := AddArtifactToInventory(inv, "one_too_many"); err == nil {
		t.Error("added an artifact to a full inventory")
	}
}

func TestGetPlayerArtifactInventory(t *testing.T) {
	manager := setupTestManager()
	playerID := createTestPlayer(manager)
	if GetPlayerArtifactInventory(playerID, manager) == nil {
		t.Error("player has no inventory")
	}
	bare := manager.World.NewEntity().AddComponent(common.PlayerComponent, &common.Player{})
	if GetPlayerArtifactInventory(bare.GetID(), manager) != nil {
		t.Error("an entity without the component has an inventory")
	}
}

func TestAvailability_IsCountedFromWhatSquadsCarry(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	inv := GetPlayerArtifactInventory(playerID, manager)
	squad1 := createTestSquadWithUnits(manager, "Squad A", 2)
	squad2 := createTestSquadWithUnits(manager, "Squad B", 2)
	squad3 := createTestSquadWithUnits(manager, "Squad C", 2)

	addArtifactToInventory(playerID, "iron_bulwark", manager)
	addArtifactToInventory(playerID, "iron_bulwark", manager)
	if !IsArtifactAvailable(inv, "iron_bulwark", manager) {
		t.Fatal("an owned, unequipped artifact is not available")
	}

	for _, squadID := range []ecs.EntityID{squad1, squad2} {
		if err := EquipArtifact(playerID, squadID, "iron_bulwark", manager); err != nil {
			t.Fatalf("equip: %v", err)
		}
	}
	if IsArtifactAvailable(inv, "iron_bulwark", manager) {
		t.Error("artifact available with both copies carried")
	}
	if err := EquipArtifact(playerID, squad3, "iron_bulwark", manager); err == nil {
		t.Error("equipped a third squad with only two copies owned")
	}
	if err := RemoveArtifactFromInventory(inv, "iron_bulwark", manager); err == nil {
		t.Error("removed a copy while every copy is carried")
	}

	instances := GetAllInstances(inv, manager)
	if len(instances) != 2 || instances[0].EquippedOn != squad1 || instances[1].EquippedOn != squad2 {
		t.Errorf("instances = %+v, want one per copy on squad A and squad B", instances)
	}

	if err := UnequipArtifact(squad1, "iron_bulwark", manager); err != nil {
		t.Fatalf("unequip: %v", err)
	}
	if !IsArtifactAvailable(inv, "iron_bulwark", manager) {
		t.Error("artifact not available after one copy was unequipped")
	}
	instances = GetAllInstances(inv, manager)
	if len(instances) != 2 || instances[0].EquippedOn != squad2 || instances[1].EquippedOn != 0 {
		t.Errorf("instances after unequip = %+v, want one carried by squad B and one available", instances)
	}

	if err := RemoveArtifactFromInventory(inv, "iron_bulwark", manager); err != nil {
		t.Errorf("remove an available copy: %v", err)
	}
	if GetInstanceCount(inv, "iron_bulwark") != 1 {
		t.Errorf("owned after removal = %d, want 1", GetInstanceCount(inv, "iron_bulwark"))
	}
	if err := RemoveArtifactFromInventory(inv, "nothing", manager); err == nil {
		t.Error("removed an artifact that is not owned")
	}
}

// Bug C19: an artifact on a destroyed squad used to stay marked as equipped on a
// squad that no longer existed: not available, not removable. Per decision D15
// it returns to the inventory, which follows from counting only living carriers.
func TestArtifactOnADestroyedSquad_ReturnsToTheInventory(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	inv := GetPlayerArtifactInventory(playerID, manager)
	doomed := createTestSquadWithUnits(manager, "Doomed", 2)
	survivor := createTestSquadWithUnits(manager, "Survivor", 2)

	addArtifactToInventory(playerID, "iron_bulwark", manager)
	if err := EquipArtifact(playerID, doomed, "iron_bulwark", manager); err != nil {
		t.Fatalf("equip: %v", err)
	}
	if IsArtifactAvailable(inv, "iron_bulwark", manager) {
		t.Fatal("test setup: the only copy should be carried")
	}

	squadcore.DisposeSquadAndUnits(doomed, manager) // what combat does to a destroyed squad

	if !IsArtifactAvailable(inv, "iron_bulwark", manager) {
		t.Fatal("artifact on a destroyed squad did not return to the inventory")
	}
	if got := SquadsCarrying("iron_bulwark", manager); len(got) != 0 {
		t.Errorf("squads carrying the artifact = %v, want none", got)
	}
	if err := EquipArtifact(playerID, survivor, "iron_bulwark", manager); err != nil {
		t.Errorf("could not equip the returned artifact on another squad: %v", err)
	}
	if GetInstanceCount(inv, "iron_bulwark") != 1 {
		t.Errorf("owned copies = %d, want still 1", GetInstanceCount(inv, "iron_bulwark"))
	}
}
