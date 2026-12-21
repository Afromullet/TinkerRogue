package artifacts

import (
	"testing"

	"game_main/core/coords"
	"game_main/tactical/combat/combatcore"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/powers/powercore"
	"game_main/templates"

	"github.com/bytearena/ecs"
)

// setupDispatcherArtifacts extends setupTestArtifacts with entries needed by dispatcher tests.
func setupDispatcherArtifacts() {
	setupTestArtifacts()
	templates.ArtifactRegistry["saboteurs_hourglass"] = &templates.ArtifactDefinition{
		ID:       "saboteurs_hourglass",
		Name:     "Saboteur's Hourglass",
		Tier:     "major",
		Behavior: BehaviorSaboteursHourglass,
	}
	templates.ArtifactRegistry["deadlock_shackles"] = &templates.ArtifactDefinition{
		ID:       "deadlock_shackles",
		Name:     "Deadlock Shackles",
		Tier:     "major",
		Behavior: BehaviorDeadlockShackles,
	}
}

// TestDispatchPostReset_SameBehaviorTwoSquads verifies that when two squads both equip
// the same behavior, DispatchPostReset fires it only once, and that a pending
// effect lands only on the squad it was queued for.
//
// Observable via SaboteursHourglass: one copy is used, so each enemy squad loses
// exactly MovementReduction, and the player's own turn start changes nothing.
func TestDispatchPostReset_SameBehaviorTwoSquads(t *testing.T) {
	manager := setupTestManager()
	setupDispatcherArtifacts()
	ArtifactBalance.SaboteursHourglass.MovementReduction = 2

	playerID := createTestPlayer(manager)
	playerFaction := combatstate.CreateCombatFaction(manager, "Player", true)
	enemyFaction := combatstate.CreateCombatFaction(manager, "Enemy", false)

	squad1 := createTestSquadWithUnits(manager, "Squad A", 2)
	squad2 := createTestSquadWithUnits(manager, "Squad B", 2)
	enemySquad := createTestSquadWithUnits(manager, "Enemy", 2)
	combatstate.AddSquadToFaction(manager, playerFaction, squad1, coords.LogicalPosition{X: 1, Y: 1})
	combatstate.AddSquadToFaction(manager, playerFaction, squad2, coords.LogicalPosition{X: 2, Y: 1})
	combatstate.AddSquadToFaction(manager, enemyFaction, enemySquad, coords.LogicalPosition{X: 8, Y: 8})

	addArtifactToInventory(playerID, "saboteurs_hourglass", manager)
	addArtifactToInventory(playerID, "saboteurs_hourglass", manager)
	if err := EquipArtifact(playerID, squad1, "saboteurs_hourglass", manager); err != nil {
		t.Fatalf("equip squad1: %v", err)
	}
	if err := EquipArtifact(playerID, squad2, "saboteurs_hourglass", manager); err != nil {
		t.Fatalf("equip squad2: %v", err)
	}

	turnMgr := combatcore.NewTurnManager(manager)
	turnMgr.InitializeCombat([]ecs.EntityID{playerFaction, enemyFaction})

	// Squad A uses its copy.
	ctx := NewBehaviorContext(powercore.NewPowerContext(manager, 0, nil), squad1)
	if err := activateBehavior(BehaviorSaboteursHourglass, 0, ctx); err != nil {
		t.Fatalf("activate: %v", err)
	}

	dispatcher := NewArtifactDispatcher(manager)
	playerStart := combatstate.MovementRemaining(combatstate.GetActionState(squad1, manager))
	enemyState := combatstate.GetActionState(enemySquad, manager)
	enemyStart := combatstate.MovementRemaining(enemyState)

	// The player's own turn start must not consume or apply the effect.
	dispatcher.DispatchPostReset(playerFaction, []ecs.EntityID{squad1, squad2})
	if got := combatstate.MovementRemaining(combatstate.GetActionState(squad1, manager)); got != playerStart {
		t.Errorf("activating side's movement = %d, want unchanged %d", got, playerStart)
	}
	if !HasPendingEffects(enemySquad, manager) {
		t.Fatal("the effect was consumed by the wrong faction's turn start")
	}

	dispatcher.DispatchPostReset(enemyFaction, []ecs.EntityID{enemySquad})

	wantMovement := enemyStart - 2
	if wantMovement < 0 {
		wantMovement = 0
	}
	if combatstate.MovementRemaining(enemyState) != wantMovement {
		t.Errorf("movement = %d, want %d (reduction should apply exactly once)", combatstate.MovementRemaining(enemyState), wantMovement)
	}
	if HasPendingEffects(enemySquad, manager) {
		t.Error("pending effects should be consumed after dispatch")
	}
}

// TestDispatchPostReset_CrossFactionPending verifies that a behavior activated against an
// enemy squad fires on the enemy faction's post-reset via the pending-effects loop,
// even when no enemy squad has the behavior equipped.
//
// This is the Deadlock Shackles cross-faction path: the behavior fires against the
// enemy during the enemy's own reset, not the player's.
func TestDispatchPostReset_CrossFactionPending(t *testing.T) {
	manager := setupTestManager()
	setupDispatcherArtifacts()

	playerFaction := combatstate.CreateCombatFaction(manager, "Player", true)
	enemyFaction := combatstate.CreateCombatFaction(manager, "Enemy", false)

	playerSquad := createTestSquadWithUnits(manager, "Player Squad", 2)
	enemySquad := createTestSquadWithUnits(manager, "Enemy Squad", 2)
	combatstate.AddSquadToFaction(manager, playerFaction, playerSquad, coords.LogicalPosition{X: 1, Y: 1})
	combatstate.AddSquadToFaction(manager, enemyFaction, enemySquad, coords.LogicalPosition{X: 5, Y: 5})

	turnMgr := combatcore.NewTurnManager(manager)
	turnMgr.InitializeCombat([]ecs.EntityID{playerFaction, enemyFaction})

	ctx := NewBehaviorContext(powercore.NewPowerContext(manager, 0, nil), playerSquad)

	if err := activateBehavior(BehaviorDeadlockShackles, enemySquad, ctx); err != nil {
		t.Fatalf("activate: %v", err)
	}
	if !HasPendingEffects(enemySquad, manager) {
		t.Fatal("expected pending effect after activation")
	}

	dispatcher := NewArtifactDispatcher(manager)
	dispatcher.DispatchPostReset(enemyFaction, []ecs.EntityID{enemySquad})

	actionState := combatstate.GetActionState(enemySquad, manager)
	if actionState == nil {
		t.Fatal("expected action state for enemy squad")
	}
	if !actionState.HasActed {
		t.Error("want HasActed = true after Deadlock Shackles fires")
	}
	if !combatstate.HasMoved(actionState) {
		t.Error("want HasMoved = true after Deadlock Shackles fires")
	}
	if combatstate.MovementRemaining(actionState) != 0 {
		t.Errorf("want MovementRemaining = 0, got %d", combatstate.MovementRemaining(actionState))
	}
	if HasPendingEffects(enemySquad, manager) {
		t.Error("pending effects should be consumed after dispatch")
	}
}

// TestDispatchOnTurnEnd_RefreshesRoundCharges verifies that DispatchOnTurnEnd
// refreshes once-per-round charges.
func TestDispatchOnTurnEnd_RefreshesRoundCharges(t *testing.T) {
	manager := setupTestManager()
	setupDispatcherArtifacts()
	squadID := createTestSquadWithUnits(manager, "Squad", 2)

	// Spend a round charge and a battle charge to simulate behaviors used this turn.
	useCharge(squadID, BehaviorChainOfCommand, ChargeOncePerRound, manager)
	useCharge(squadID, BehaviorTwinStrike, ChargeOncePerBattle, manager)
	if IsChargeAvailable(squadID, BehaviorChainOfCommand, manager) {
		t.Fatal("setup: charge should be spent before DispatchOnTurnEnd")
	}

	dispatcher := NewArtifactDispatcher(manager)
	dispatcher.DispatchOnTurnEnd(1)

	if !IsChargeAvailable(squadID, BehaviorChainOfCommand, manager) {
		t.Error("round charge not refreshed by DispatchOnTurnEnd")
	}
	if IsChargeAvailable(squadID, BehaviorTwinStrike, manager) {
		t.Error("a once-per-battle charge was refreshed at turn end")
	}
}

// The validated entry point enforces who may activate what, when, and on whom.
// The combat screen used to do the target-side check itself and nothing checked
// whose turn it was or whether the faction even had the artifact.
func TestDispatcherActivate_EnforcesTheRules(t *testing.T) {
	manager := setupTestManager()
	setupDispatcherArtifacts()

	playerID := createTestPlayer(manager)
	playerFaction := combatstate.CreateCombatFaction(manager, "Player", true)
	enemyFaction := combatstate.CreateCombatFaction(manager, "Enemy", false)
	playerSquad := createTestSquadWithUnits(manager, "Player Squad", 2)
	enemySquad := createTestSquadWithUnits(manager, "Enemy Squad", 2)
	combatstate.AddSquadToFaction(manager, playerFaction, playerSquad, coords.LogicalPosition{X: 1, Y: 1})
	combatstate.AddSquadToFaction(manager, enemyFaction, enemySquad, coords.LogicalPosition{X: 5, Y: 5})

	turnMgr := combatcore.NewTurnManager(manager)
	turnMgr.InitializeCombat([]ecs.EntityID{playerFaction, enemyFaction})
	if turnMgr.GetCurrentFaction() != playerFaction { // turn order is shuffled
		if err := turnMgr.EndTurn(); err != nil {
			t.Fatal(err)
		}
	}

	dispatcher := NewArtifactDispatcher(manager)

	// Nobody in the faction has it equipped yet.
	if err := dispatcher.Activate(playerFaction, BehaviorDeadlockShackles, enemySquad); err == nil {
		t.Fatal("activated an artifact no squad has equipped")
	}

	addArtifactToInventory(playerID, "deadlock_shackles", manager)
	if err := EquipArtifact(playerID, playerSquad, "deadlock_shackles", manager); err != nil {
		t.Fatalf("equip: %v", err)
	}

	// Deadlock Shackles works on enemies.
	if err := dispatcher.Activate(playerFaction, BehaviorDeadlockShackles, playerSquad); err == nil {
		t.Error("activated an enemy-targeting artifact on a friendly squad")
	}
	if err := dispatcher.Activate(playerFaction, BehaviorDeadlockShackles, 0); err == nil {
		t.Error("activated a targeted artifact with no target")
	}
	// Not the enemy's to use, and not on the enemy's behalf.
	if err := dispatcher.Activate(enemyFaction, BehaviorDeadlockShackles, playerSquad); err == nil {
		t.Error("a faction activated an artifact out of turn")
	}
	if err := dispatcher.Activate(playerFaction, "no_such_behavior", enemySquad); err == nil {
		t.Error("activated an unknown behavior")
	}
	if err := dispatcher.Activate(playerFaction, BehaviorEngagementChains, enemySquad); err == nil {
		t.Error("activated a behavior that is not activated by choice")
	}
	if !IsChargeAvailable(playerSquad, BehaviorDeadlockShackles, manager) || HasPendingEffects(enemySquad, manager) {
		t.Fatal("a refused activation spent the charge or queued an effect")
	}

	if err := dispatcher.Activate(playerFaction, BehaviorDeadlockShackles, enemySquad); err != nil {
		t.Fatalf("valid activation refused: %v", err)
	}
	if IsChargeAvailable(playerSquad, BehaviorDeadlockShackles, manager) || dispatcher.CanActivate(playerFaction, BehaviorDeadlockShackles) {
		t.Error("charge not spent by a successful activation")
	}
	if err := dispatcher.Activate(playerFaction, BehaviorDeadlockShackles, enemySquad); err == nil {
		t.Error("activated again with no charge")
	}

	// On the enemy's turn the player faction cannot activate anything.
	if err := turnMgr.EndTurn(); err != nil {
		t.Fatal(err)
	}
	ClearCombatState(manager) // charge back, so only the turn check can refuse
	if err := dispatcher.Activate(playerFaction, BehaviorDeadlockShackles, enemySquad); err == nil {
		t.Error("activated an artifact during the enemy's turn")
	}
}

// Decision D15: charges belong to a copy. Two squads carrying the same artifact
// have a charge each; the old tracker keyed charges by behavior name, so the
// second copy was dead weight. Nothing carries over between battles.
func TestCharges_ArePerCopyAndPerBattle(t *testing.T) {
	manager := setupTestManager()
	setupDispatcherArtifacts()

	playerID := createTestPlayer(manager)
	playerFaction := combatstate.CreateCombatFaction(manager, "Player", true)
	enemyFaction := combatstate.CreateCombatFaction(manager, "Enemy", false)
	squadA := createTestSquadWithUnits(manager, "Squad A", 2)
	squadB := createTestSquadWithUnits(manager, "Squad B", 2)
	enemy1 := createTestSquadWithUnits(manager, "Enemy 1", 2)
	enemy2 := createTestSquadWithUnits(manager, "Enemy 2", 2)
	combatstate.AddSquadToFaction(manager, playerFaction, squadA, coords.LogicalPosition{X: 1, Y: 1})
	combatstate.AddSquadToFaction(manager, playerFaction, squadB, coords.LogicalPosition{X: 2, Y: 1})
	combatstate.AddSquadToFaction(manager, enemyFaction, enemy1, coords.LogicalPosition{X: 7, Y: 7})
	combatstate.AddSquadToFaction(manager, enemyFaction, enemy2, coords.LogicalPosition{X: 8, Y: 7})

	for _, squadID := range []ecs.EntityID{squadA, squadB} {
		addArtifactToInventory(playerID, "deadlock_shackles", manager)
		if err := EquipArtifact(playerID, squadID, "deadlock_shackles", manager); err != nil {
			t.Fatalf("equip: %v", err)
		}
	}

	turnMgr := combatcore.NewTurnManager(manager)
	turnMgr.InitializeCombat([]ecs.EntityID{playerFaction, enemyFaction})
	if turnMgr.GetCurrentFaction() != playerFaction { // turn order is shuffled
		if err := turnMgr.EndTurn(); err != nil {
			t.Fatal(err)
		}
	}

	dispatcher := NewArtifactDispatcher(manager)
	if err := dispatcher.Activate(playerFaction, BehaviorDeadlockShackles, enemy1); err != nil {
		t.Fatalf("first copy: %v", err)
	}
	spentA := !IsChargeAvailable(squadA, BehaviorDeadlockShackles, manager)
	spentB := !IsChargeAvailable(squadB, BehaviorDeadlockShackles, manager)
	if spentA == spentB {
		t.Fatalf("the first activation should spend exactly one copy (A spent %v, B spent %v)", spentA, spentB)
	}
	if !dispatcher.CanActivate(playerFaction, BehaviorDeadlockShackles) {
		t.Fatal("the second copy is not usable")
	}
	if err := dispatcher.Activate(playerFaction, BehaviorDeadlockShackles, enemy2); err != nil {
		t.Fatalf("second copy: %v", err)
	}
	if err := dispatcher.Activate(playerFaction, BehaviorDeadlockShackles, enemy1); err == nil {
		t.Error("activated a third time with two copies")
	}
	if !HasPendingEffects(enemy1, manager) || !HasPendingEffects(enemy2, manager) {
		t.Error("each activation should leave its effect on its own target")
	}

	// A new battle starts clean.
	ClearCombatState(manager)
	if !dispatcher.CanActivate(playerFaction, BehaviorDeadlockShackles) {
		t.Error("charges carried over after the battle state was cleared")
	}
	if HasPendingEffects(enemy1, manager) || HasPendingEffects(enemy2, manager) {
		t.Error("pending effects carried over after the battle state was cleared")
	}
}
