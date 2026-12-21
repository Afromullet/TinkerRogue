package combatstate_test

import (
	"testing"

	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/squads/squadcore"
	testfx "game_main/testing"

	"github.com/bytearena/ecs"
)

const unitSpeed = 4

func newSquad(manager *common.EntityManager) ecs.EntityID {
	squad := manager.World.NewEntity()
	squadID := squad.GetID()
	squad.AddComponent(squadcore.SquadComponent, &squadcore.SquadData{SquadID: squadID, Name: "Squad"})
	unit := manager.World.NewEntity()
	unit.AddComponent(squadcore.SquadMemberComponent, &squadcore.SquadMemberData{SquadID: squadID})
	unit.AddComponent(common.AttributeComponent, &common.Attributes{MovementSpeed: unitSpeed, CurrentHealth: 10, CanAct: true})
	return squadID
}

func enrolledSquad(t *testing.T, manager *common.EntityManager) ecs.EntityID {
	t.Helper()
	faction := combatstate.CreateCombatFaction(manager, "Faction", true)
	squadID := newSquad(manager)
	if err := combatstate.AddSquadToFaction(manager, faction, squadID, coords.LogicalPosition{X: 3, Y: 3}); err != nil {
		t.Fatalf("AddSquadToFaction: %v", err)
	}
	return squadID
}

// Bug C22: action state used to be a separate entity, and a squad ended up with
// two of them. It is now a component on the squad, present exactly while the
// squad is in combat.
func TestActionState_LivesOnTheSquadWhileInCombat(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	squadID := newSquad(manager)

	if combatstate.GetActionState(squadID, manager) != nil {
		t.Fatal("a squad outside combat has an action state")
	}
	if combatstate.CanSquadAct(squadID, manager) || combatstate.CanSquadMove(squadID, manager) {
		t.Error("a squad outside combat can act or move")
	}

	faction := combatstate.CreateCombatFaction(manager, "Faction", true)
	if err := combatstate.AddSquadToFaction(manager, faction, squadID, coords.LogicalPosition{X: 3, Y: 3}); err != nil {
		t.Fatalf("AddSquadToFaction: %v", err)
	}
	state := combatstate.GetActionState(squadID, manager)
	if state == nil {
		t.Fatal("enrolled squad has no action state")
	}
	if state.HasActed || combatstate.HasMoved(state) || combatstate.MovementRemaining(state) != unitSpeed {
		t.Errorf("fresh action state = %+v, want unused with %d movement", *state, unitSpeed)
	}

	// Asking again does not replace it.
	combatstate.SpendMovement(squadID, 1, manager)
	combatstate.EnsureActionState(squadID, manager)
	if got := combatstate.GetActionState(squadID, manager); got != state || combatstate.MovementRemaining(got) != unitSpeed-1 {
		t.Error("EnsureActionState replaced an existing action state")
	}

	combatstate.RemoveCombatMembership(manager.FindEntityByID(squadID))
	if combatstate.GetActionState(squadID, manager) != nil {
		t.Error("action state survived leaving combat")
	}
	if combatstate.GetSquadFaction(squadID, manager) != 0 {
		t.Error("faction membership survived leaving combat")
	}
}

// "Has moved" and "movement remaining" are one fact: allowance and spent.
func TestActionState_MovementIsOneFact(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	squadID := enrolledSquad(t, manager)
	state := combatstate.GetActionState(squadID, manager)

	combatstate.SpendMovement(squadID, 3, manager)
	if !combatstate.HasMoved(state) || combatstate.MovementRemaining(state) != 1 {
		t.Errorf("after spending 3 of 4: moved=%v remaining=%d", combatstate.HasMoved(state), combatstate.MovementRemaining(state))
	}

	// Cannot spend more than is left.
	combatstate.SpendMovement(squadID, 10, manager)
	if combatstate.MovementRemaining(state) != 0 || combatstate.CanSquadMove(squadID, manager) {
		t.Errorf("overspending left %d movement", combatstate.MovementRemaining(state))
	}

	// Undoing the whole move restores both facts at once.
	combatstate.RefundMovement(squadID, 4, manager)
	if combatstate.HasMoved(state) || combatstate.MovementRemaining(state) != unitSpeed {
		t.Errorf("after refund: moved=%v remaining=%d, want unmoved with %d", combatstate.HasMoved(state), combatstate.MovementRemaining(state), unitSpeed)
	}
	combatstate.RefundMovement(squadID, 4, manager) // nothing left to refund
	if combatstate.MovementRemaining(state) != unitSpeed {
		t.Errorf("refunding unspent movement changed remaining to %d", combatstate.MovementRemaining(state))
	}

	// Reducing takes from what is left, not from what was moved.
	combatstate.SpendMovement(squadID, 1, manager)
	combatstate.ReduceMovement(squadID, 2, manager)
	if combatstate.MovementRemaining(state) != 1 || !combatstate.HasMoved(state) {
		t.Errorf("after moving 1 and losing 2: remaining=%d moved=%v, want 1 and true", combatstate.MovementRemaining(state), combatstate.HasMoved(state))
	}
	combatstate.ReduceMovement(squadID, 99, manager)
	if combatstate.MovementRemaining(state) != 0 {
		t.Errorf("reduced below zero: remaining=%d", combatstate.MovementRemaining(state))
	}

	// A fresh allowance clears "has moved".
	combatstate.RefreshMovement(squadID, unitSpeed, manager)
	if combatstate.HasMoved(state) || combatstate.MovementRemaining(state) != unitSpeed {
		t.Errorf("after refresh: moved=%v remaining=%d", combatstate.HasMoved(state), combatstate.MovementRemaining(state))
	}
}

func TestActionState_TurnLifecycle(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	squadID := enrolledSquad(t, manager)

	combatstate.MarkSquadAsActed(squadID, manager)
	if combatstate.CanSquadAct(squadID, manager) {
		t.Error("squad can act after acting")
	}
	if combatstate.IsTurnSpent(squadID, manager) {
		t.Error("turn reported spent while movement remains")
	}
	combatstate.RestoreAction(squadID, manager)
	if !combatstate.CanSquadAct(squadID, manager) {
		t.Error("RestoreAction did not give the action back")
	}

	combatstate.EndSquadTurn(squadID, manager)
	if !combatstate.IsTurnSpent(squadID, manager) || combatstate.CanSquadAct(squadID, manager) || combatstate.CanSquadMove(squadID, manager) {
		t.Error("EndSquadTurn left something to do")
	}

	combatstate.StartSquadTurn(squadID, 2, manager)
	state := combatstate.GetActionState(squadID, manager)
	if state.HasActed || combatstate.HasMoved(state) || combatstate.MovementRemaining(state) != 2 {
		t.Errorf("after StartSquadTurn(2): %+v", *state)
	}
}
