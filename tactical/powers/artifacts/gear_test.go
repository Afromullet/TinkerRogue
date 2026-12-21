package artifacts

import (
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatcore"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/powers/effects"
	"game_main/tactical/powers/powercore"
	"game_main/tactical/squads/squadcore"
	"game_main/templates"
	testfx "game_main/testing"
	"testing"

	"github.com/bytearena/ecs"
)

// setupTestManager creates a test EntityManager with all subsystems initialized.
func setupTestManager() *common.EntityManager {
	// Ensure game config is populated for tests that reference it
	if templates.GameConfig.Player.Limits.MaxArtifactsPerCommander == 0 {
		templates.GameConfig.Player.Limits.MaxArtifactsPerCommander = 30
	}
	manager := testfx.NewTestEntityManager()
	if err := squadcore.InitializeSquadData(manager); err != nil {
		panic(err)
	}
	common.InitializeSubsystems(manager)
	return manager
}

// setupTestArtifacts populates the artifact registry with test data.
func setupTestArtifacts() {
	templates.ArtifactRegistry = make(map[string]*templates.ArtifactDefinition)
	templates.ArtifactRegistry["iron_bulwark"] = &templates.ArtifactDefinition{
		ID:   "iron_bulwark",
		Name: "Iron Bulwark",
		Tier: "minor",
		StatModifiers: []templates.ArtifactStatModifier{
			{Stat: "armor", Modifier: 2},
		},
	}
	templates.ArtifactRegistry["berserkers_torc"] = &templates.ArtifactDefinition{
		ID:   "berserkers_torc",
		Name: "Berserker's Torc",
		Tier: "minor",
		StatModifiers: []templates.ArtifactStatModifier{
			{Stat: "strength", Modifier: 2},
			{Stat: "armor", Modifier: -1},
		},
	}
	templates.ArtifactRegistry["keen_edge_whetstone"] = &templates.ArtifactDefinition{
		ID:   "keen_edge_whetstone",
		Name: "Keen Edge Whetstone",
		Tier: "minor",
		StatModifiers: []templates.ArtifactStatModifier{
			{Stat: "weapon", Modifier: 2},
		},
	}
	templates.ArtifactRegistry["twin_strike"] = &templates.ArtifactDefinition{
		ID:       "twin_strike",
		Name:     "Twin Strike Banner",
		Tier:     "major",
		Behavior: BehaviorTwinStrike,
	}
}

// createTestPlayer creates a player entity with an artifact inventory.
func createTestPlayer(manager *common.EntityManager) ecs.EntityID {
	entity := manager.World.NewEntity().
		AddComponent(common.PlayerComponent, &common.Player{}).
		AddComponent(ArtifactInventoryComponent, NewArtifactInventory(20))
	return entity.GetID()
}

// createTestSquadWithUnits creates a squad entity with units for testing.
func createTestSquadWithUnits(manager *common.EntityManager, name string, unitCount int) ecs.EntityID {
	squadEntity := manager.World.NewEntity()
	squadID := squadEntity.GetID()

	squadEntity.AddComponent(squadcore.SquadComponent, &squadcore.SquadData{
		SquadID: squadID,
		Name:    name,
	})

	for i := 0; i < unitCount; i++ {
		unitEntity := manager.World.NewEntity()
		unitEntity.AddComponent(common.AttributeComponent, &common.Attributes{
			Strength:      10,
			Dexterity:     10,
			Armor:         2,
			Weapon:        2,
			MovementSpeed: 5,
			AttackRange:   1,
			CurrentHealth: 30,
			CanAct:        true,
		})
		unitEntity.AddComponent(squadcore.SquadMemberComponent, &squadcore.SquadMemberData{
			SquadID: squadID,
		})
	}

	return squadID
}

// addArtifactToInventory is a test helper that adds an artifact to the player inventory.
func addArtifactToInventory(playerID ecs.EntityID, artifactID string, manager *common.EntityManager) {
	inv := GetPlayerArtifactInventory(playerID, manager)
	if err := AddArtifactToInventory(inv, artifactID); err != nil {
		panic(err)
	}
}

// hasSpecificArtifactInFaction checks if any squad in the given list has a specific artifact equipped.
func hasSpecificArtifactInFaction(squadIDs []ecs.EntityID, artifactID string, manager *common.EntityManager) bool {
	for _, squadID := range squadIDs {
		data := GetEquipmentData(squadID, manager)
		if data == nil {
			continue
		}
		for _, equipped := range data.EquippedArtifacts {
			if equipped == artifactID {
				return true
			}
		}
	}
	return false
}

// containsArtifact checks if EquippedArtifacts contains the given artifact ID.
func containsArtifact(data *EquipmentData, artifactID string) bool {
	for _, id := range data.EquippedArtifacts {
		if id == artifactID {
			return true
		}
	}
	return false
}

// ========================================
// EQUIP / UNEQUIP TESTS
// ========================================

func TestEquipUnknownArtifact(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	squadID := createTestSquadWithUnits(manager, "Test Squad", 3)

	err := EquipArtifact(playerID, squadID, "nonexistent_artifact", manager)
	if err == nil {
		t.Error("Expected error for unknown artifact")
	}
}

// ========================================
// OWNERSHIP TESTS
// ========================================

func TestEquipRequiresOwnership(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	squadID := createTestSquadWithUnits(manager, "Test Squad", 3)

	// Try to equip without adding to inventory first
	err := EquipArtifact(playerID, squadID, "iron_bulwark", manager)
	if err == nil {
		t.Error("Expected error when equipping artifact not in inventory")
	}
}

func TestEquipAlreadyEquippedElsewhere(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	squad1 := createTestSquadWithUnits(manager, "Squad A", 3)
	squad2 := createTestSquadWithUnits(manager, "Squad B", 3)
	addArtifactToInventory(playerID, "iron_bulwark", manager)

	// Equip on first squad
	err := EquipArtifact(playerID, squad1, "iron_bulwark", manager)
	if err != nil {
		t.Fatalf("Failed to equip on squad 1: %v", err)
	}

	// Try to equip same artifact on second squad
	err = EquipArtifact(playerID, squad2, "iron_bulwark", manager)
	if err == nil {
		t.Error("Expected error when equipping artifact already on another squad")
	}
}

func TestUnequipReturnsToInventory(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	squadID := createTestSquadWithUnits(manager, "Test Squad", 3)
	addArtifactToInventory(playerID, "iron_bulwark", manager)

	EquipArtifact(playerID, squadID, "iron_bulwark", manager)

	inv := GetPlayerArtifactInventory(playerID, manager)
	if IsArtifactAvailable(inv, "iron_bulwark", manager) {
		t.Error("Artifact should be marked equipped, not available")
	}

	UnequipArtifact(squadID, "iron_bulwark", manager)

	if !IsArtifactAvailable(inv, "iron_bulwark", manager) {
		t.Error("Artifact should be available after unequip")
	}
}

// ========================================
// APPLY EFFECTS TESTS
// ========================================

func TestApplyArtifactStatEffects_SingleStat(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	squadID := createTestSquadWithUnits(manager, "Test Squad", 3)
	addArtifactToInventory(playerID, "iron_bulwark", manager)

	EquipArtifact(playerID, squadID, "iron_bulwark", manager)

	unitIDs := squadcore.GetUnitIDsInSquad(squadID, manager)
	// Record original armor
	origArmor := make(map[ecs.EntityID]int)
	for _, uid := range unitIDs {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, uid, common.AttributeComponent)
		origArmor[uid] = attr.Armor
	}

	ApplyArtifactStatEffects([]ecs.EntityID{squadID}, manager)

	for _, uid := range unitIDs {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, uid, common.AttributeComponent)
		expected := origArmor[uid] + 2
		if attr.Armor != expected {
			t.Errorf("Unit %d: expected armor %d, got %d", uid, expected, attr.Armor)
		}
	}
}

func TestApplyArtifactStatEffects_MultiStat(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	squadID := createTestSquadWithUnits(manager, "Test Squad", 2)
	addArtifactToInventory(playerID, "berserkers_torc", manager)

	EquipArtifact(playerID, squadID, "berserkers_torc", manager)

	unitIDs := squadcore.GetUnitIDsInSquad(squadID, manager)
	origStr := make(map[ecs.EntityID]int)
	origArmor := make(map[ecs.EntityID]int)
	for _, uid := range unitIDs {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, uid, common.AttributeComponent)
		origStr[uid] = attr.Strength
		origArmor[uid] = attr.Armor
	}

	ApplyArtifactStatEffects([]ecs.EntityID{squadID}, manager)

	for _, uid := range unitIDs {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, uid, common.AttributeComponent)
		if attr.Strength != origStr[uid]+2 {
			t.Errorf("Unit %d: expected strength %d, got %d", uid, origStr[uid]+2, attr.Strength)
		}
		if attr.Armor != origArmor[uid]-1 {
			t.Errorf("Unit %d: expected armor %d, got %d", uid, origArmor[uid]-1, attr.Armor)
		}
	}
}

func TestApplyArtifactStatEffects_NoArtifact(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	squadID := createTestSquadWithUnits(manager, "Test Squad", 3)

	unitIDs := squadcore.GetUnitIDsInSquad(squadID, manager)
	origArmor := make(map[ecs.EntityID]int)
	for _, uid := range unitIDs {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, uid, common.AttributeComponent)
		origArmor[uid] = attr.Armor
	}

	// Apply with no artifact equipped -- should be no-op
	ApplyArtifactStatEffects([]ecs.EntityID{squadID}, manager)

	for _, uid := range unitIDs {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, uid, common.AttributeComponent)
		if attr.Armor != origArmor[uid] {
			t.Errorf("Unit %d: armor changed unexpectedly from %d to %d", uid, origArmor[uid], attr.Armor)
		}
	}
}

func TestApplyArtifactStatEffects_EmptySquadList(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()

	// Should not panic with empty list
	ApplyArtifactStatEffects([]ecs.EntityID{}, manager)
}

// ========================================
// FACTION QUERY TESTS
// ========================================

func TestHasSpecificArtifactInFaction(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)

	squad1 := createTestSquadWithUnits(manager, "Squad A", 2)
	squad2 := createTestSquadWithUnits(manager, "Squad B", 2)
	addArtifactToInventory(playerID, "twin_strike", manager)

	EquipArtifact(playerID, squad2, "twin_strike", manager)

	squadIDs := []ecs.EntityID{squad1, squad2}

	if !hasSpecificArtifactInFaction(squadIDs, "twin_strike", manager) {
		t.Error("Expected to find twin_strike in faction squads")
	}

	if hasSpecificArtifactInFaction(squadIDs, "iron_bulwark", manager) {
		t.Error("Should not find iron_bulwark in faction squads")
	}
}

// ========================================
// MULTI-INSTANCE INTEGRATION TESTS
// ========================================

func TestEquipSameArtifactOnTwoSquads(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	squad1 := createTestSquadWithUnits(manager, "Squad A", 3)
	squad2 := createTestSquadWithUnits(manager, "Squad B", 3)

	// Add two copies of iron_bulwark
	addArtifactToInventory(playerID, "iron_bulwark", manager)
	addArtifactToInventory(playerID, "iron_bulwark", manager)

	// Equip on both squads
	if err := EquipArtifact(playerID, squad1, "iron_bulwark", manager); err != nil {
		t.Fatalf("Failed to equip on squad 1: %v", err)
	}
	if err := EquipArtifact(playerID, squad2, "iron_bulwark", manager); err != nil {
		t.Fatalf("Failed to equip on squad 2: %v", err)
	}

	// Verify both squads have the artifact
	data1 := GetEquipmentData(squad1, manager)
	data2 := GetEquipmentData(squad2, manager)
	if !containsArtifact(data1, "iron_bulwark") {
		t.Error("Squad 1 should have iron_bulwark equipped")
	}
	if !containsArtifact(data2, "iron_bulwark") {
		t.Error("Squad 2 should have iron_bulwark equipped")
	}

	// No more available copies
	inv := GetPlayerArtifactInventory(playerID, manager)
	if IsArtifactAvailable(inv, "iron_bulwark", manager) {
		t.Error("All copies should be equipped")
	}
}

func TestSeedAllArtifacts(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)

	inv := GetPlayerArtifactInventory(playerID, manager)
	for id := range templates.ArtifactRegistry {
		for i := 0; i < 3; i++ {
			if err := AddArtifactToInventory(inv, id); err != nil {
				t.Fatalf("Failed to seed artifact %q copy %d: %v", id, i+1, err)
			}
		}
	}

	current, _ := GetArtifactCount(inv)
	expected := len(templates.ArtifactRegistry) * 3
	if current != expected {
		t.Errorf("Expected %d total instances, got %d", expected, current)
	}
}

// ========================================
// ACTIVATION TESTS (via ActivateArtifact)
// ========================================

func TestActivateTwinStrike(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()

	factionID := combatstate.CreateCombatFaction(manager, "Player", true)

	squadID := createTestSquadWithUnits(manager, "Test Squad", 3)
	combatstate.AddSquadToFaction(manager, factionID, squadID, coords.LogicalPosition{X: 5, Y: 5})

	turnMgr := combatcore.NewTurnManager(manager)
	turnMgr.InitializeCombat([]ecs.EntityID{factionID})

	// Squad must have already attacked for twin_strike to work
	actionState := combatstate.GetActionState(squadID, manager)
	if actionState == nil {
		t.Fatal("Expected action state")
	}
	actionState.HasActed = true

	ctx := NewBehaviorContext(powercore.NewPowerContext(manager, 0, nil), squadID)

	err := activateBehavior(BehaviorTwinStrike, squadID, ctx)
	if err != nil {
		t.Fatalf("Failed to activate Twin Strike: %v", err)
	}

	if actionState.HasActed {
		t.Error("Expected HasActed to be false after Twin Strike activation")
	}
	if IsChargeAvailable(squadID, BehaviorTwinStrike, manager) {
		t.Error("Expected twin_strike charge to be consumed")
	}

	// Second activation should fail (charge consumed)
	actionState.HasActed = true
	err = activateBehavior(BehaviorTwinStrike, squadID, ctx)
	if err == nil {
		t.Error("Expected error on second activation")
	}
}

func TestActivateTwinStrike_NotYetAttacked(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()

	factionID := combatstate.CreateCombatFaction(manager, "Player", true)

	squadID := createTestSquadWithUnits(manager, "Test Squad", 3)
	combatstate.AddSquadToFaction(manager, factionID, squadID, coords.LogicalPosition{X: 5, Y: 5})

	turnMgr := combatcore.NewTurnManager(manager)
	turnMgr.InitializeCombat([]ecs.EntityID{factionID})

	// Squad has NOT attacked yet — twin_strike should fail
	ctx := NewBehaviorContext(powercore.NewPowerContext(manager, 0, nil), squadID)

	err := activateBehavior(BehaviorTwinStrike, squadID, ctx)
	if err == nil {
		t.Error("Expected error when activating Twin Strike on squad that hasn't attacked")
	}
	if !IsChargeAvailable(squadID, BehaviorTwinStrike, manager) {
		t.Error("Expected twin_strike charge to still be available after failed activation")
	}
}

func TestActivateSaboteursHourglass(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()

	playerFaction := combatstate.CreateCombatFaction(manager, "Player", true)
	enemyFaction := combatstate.CreateCombatFaction(manager, "Enemy", false)
	playerSquad := createTestSquadWithUnits(manager, "Player Squad", 2)
	ally := createTestSquadWithUnits(manager, "Ally", 2)
	enemy1 := createTestSquadWithUnits(manager, "Enemy 1", 2)
	enemy2 := createTestSquadWithUnits(manager, "Enemy 2", 2)
	combatstate.AddSquadToFaction(manager, playerFaction, playerSquad, coords.LogicalPosition{X: 1, Y: 1})
	combatstate.AddSquadToFaction(manager, playerFaction, ally, coords.LogicalPosition{X: 2, Y: 1})
	combatstate.AddSquadToFaction(manager, enemyFaction, enemy1, coords.LogicalPosition{X: 7, Y: 7})
	combatstate.AddSquadToFaction(manager, enemyFaction, enemy2, coords.LogicalPosition{X: 8, Y: 7})

	ctx := NewBehaviorContext(powercore.NewPowerContext(manager, 0, nil), playerSquad)

	if err := activateBehavior(BehaviorSaboteursHourglass, 0, ctx); err != nil {
		t.Fatalf("Failed to activate Saboteur's Hourglass: %v", err)
	}

	// The effect waits on every enemy squad and on nobody else.
	if !HasPendingEffects(enemy1, manager) || !HasPendingEffects(enemy2, manager) {
		t.Error("Expected a pending effect on every enemy squad")
	}
	if HasPendingEffects(playerSquad, manager) || HasPendingEffects(ally, manager) {
		t.Error("The activating side has a pending effect")
	}
	if IsChargeAvailable(playerSquad, BehaviorSaboteursHourglass, manager) {
		t.Error("Expected saboteurs_hourglass charge to be consumed")
	}

	if err := activateBehavior(BehaviorSaboteursHourglass, 0, ctx); err == nil {
		t.Error("Expected error on second activation")
	}
}

// ========================================
// NEW BEHAVIOR TESTS
// ========================================

func TestDeadlockShackles_SkipsActivation(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()

	playerFaction := combatstate.CreateCombatFaction(manager, "Player", true)
	enemyFaction := combatstate.CreateCombatFaction(manager, "Enemy", false)

	playerSquad := createTestSquadWithUnits(manager, "Player Squad", 3)
	enemySquad := createTestSquadWithUnits(manager, "Enemy Squad", 3)

	combatstate.AddSquadToFaction(manager, playerFaction, playerSquad, coords.LogicalPosition{X: 1, Y: 1})
	combatstate.AddSquadToFaction(manager, enemyFaction, enemySquad, coords.LogicalPosition{X: 5, Y: 5})

	turnMgr := combatcore.NewTurnManager(manager)
	turnMgr.InitializeCombat([]ecs.EntityID{playerFaction, enemyFaction})

	ctx := NewBehaviorContext(powercore.NewPowerContext(manager, 0, nil), playerSquad)

	// Activate Deadlock Shackles targeting enemy squad
	err := activateBehavior(BehaviorDeadlockShackles, enemySquad, ctx)
	if err != nil {
		t.Fatalf("Failed to activate Deadlock Shackles: %v", err)
	}

	// Simulate enemy faction's PostReset
	b := GetBehavior(BehaviorDeadlockShackles)
	b.OnPostReset(ctx, enemyFaction, []ecs.EntityID{enemySquad})

	actionState := combatstate.GetActionState(enemySquad, manager)
	if actionState == nil {
		t.Fatal("Expected action state for enemy squad")
	}
	if !actionState.HasActed {
		t.Error("Expected HasActed = true")
	}
	if !combatstate.HasMoved(actionState) {
		t.Error("Expected HasMoved = true")
	}
	if combatstate.MovementRemaining(actionState) != 0 {
		t.Errorf("Expected MovementRemaining = 0, got %d", combatstate.MovementRemaining(actionState))
	}
}

func TestChainOfCommand_PassFullAction(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)

	// Register chain of command artifact
	templates.ArtifactRegistry["chain_of_command"] = &templates.ArtifactDefinition{
		ID:       "chain_of_command",
		Name:     "Chain of Command Scepter",
		Tier:     "major",
		Behavior: BehaviorChainOfCommand,
	}

	factionID := combatstate.CreateCombatFaction(manager, "Player", true)

	sourceSquad := createTestSquadWithUnits(manager, "Source Squad", 3)
	targetSquad := createTestSquadWithUnits(manager, "Target Squad", 3)

	// Place squads far apart to prove no adjacency restriction
	combatstate.AddSquadToFaction(manager, factionID, sourceSquad, coords.LogicalPosition{X: 1, Y: 1})
	combatstate.AddSquadToFaction(manager, factionID, targetSquad, coords.LogicalPosition{X: 9, Y: 9})

	// Equip chain of command on source squad
	addArtifactToInventory(playerID, "chain_of_command", manager)
	EquipArtifact(playerID, sourceSquad, "chain_of_command", manager)

	turnMgr := combatcore.NewTurnManager(manager)
	turnMgr.InitializeCombat([]ecs.EntityID{factionID})

	// Mark target as fully spent (acted + moved + no movement)
	targetState := combatstate.GetActionState(targetSquad, manager)
	if targetState == nil {
		t.Fatal("Expected action state for target squad")
	}
	combatstate.EndSquadTurn(targetSquad, manager)

	ctx := NewBehaviorContext(powercore.NewPowerContext(manager, 0, nil), sourceSquad)

	err := activateBehavior(BehaviorChainOfCommand, targetSquad, ctx)
	if err != nil {
		t.Fatalf("Failed to activate Chain of Command: %v", err)
	}

	// Verify source squad is fully spent
	sourceState := combatstate.GetActionState(sourceSquad, manager)
	if sourceState == nil {
		t.Fatal("Expected action state for source squad")
	}
	if !sourceState.HasActed {
		t.Error("Expected source squad HasActed = true")
	}
	if !combatstate.HasMoved(sourceState) {
		t.Error("Expected source squad HasMoved = true")
	}
	if combatstate.MovementRemaining(sourceState) != 0 {
		t.Errorf("Expected source squad MovementRemaining = 0, got %d", combatstate.MovementRemaining(sourceState))
	}

	// Verify target squad is fully reset
	if targetState.HasActed {
		t.Error("Expected target squad HasActed = false")
	}
	if combatstate.HasMoved(targetState) {
		t.Error("Expected target squad HasMoved = false")
	}
	if combatstate.MovementRemaining(targetState) <= 0 {
		t.Errorf("Expected target squad MovementRemaining > 0, got %d", combatstate.MovementRemaining(targetState))
	}

	if IsChargeAvailable(sourceSquad, BehaviorChainOfCommand, manager) {
		t.Error("Expected chain_of_command charge to be consumed")
	}
}

// ========================================
// CLEANUP INTEGRATION TEST
// ========================================

func TestArtifactStatEffectsCleanedByRemoveAll(t *testing.T) {
	manager := setupTestManager()
	setupTestArtifacts()
	playerID := createTestPlayer(manager)
	squadID := createTestSquadWithUnits(manager, "Test Squad", 2)
	addArtifactToInventory(playerID, "iron_bulwark", manager)

	EquipArtifact(playerID, squadID, "iron_bulwark", manager)

	unitIDs := squadcore.GetUnitIDsInSquad(squadID, manager)
	origArmor := make(map[ecs.EntityID]int)
	for _, uid := range unitIDs {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, uid, common.AttributeComponent)
		origArmor[uid] = attr.Armor
	}

	ApplyArtifactStatEffects([]ecs.EntityID{squadID}, manager)

	// Verify effects applied
	for _, uid := range unitIDs {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, uid, common.AttributeComponent)
		if attr.Armor != origArmor[uid]+2 {
			t.Fatalf("Setup failed: armor not applied correctly")
		}
	}

	// Remove all effects (same as combat cleanup)
	for _, uid := range unitIDs {
		effects.RemoveAllEffects(uid, manager)
	}

	// Verify effects reversed
	for _, uid := range unitIDs {
		attr := common.GetComponentTypeByID[*common.Attributes](manager, uid, common.AttributeComponent)
		if attr.Armor != origArmor[uid] {
			t.Errorf("Unit %d: expected armor %d after cleanup, got %d", uid, origArmor[uid], attr.Armor)
		}
	}
}
