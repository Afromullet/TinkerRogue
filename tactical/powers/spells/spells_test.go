package spells

import (
	"testing"

	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/squads/squadcore"
	"game_main/templates"
	testfx "game_main/testing"

	"github.com/bytearena/ecs"
)

func spellTestSquad(manager *common.EntityManager, hps ...int) (ecs.EntityID, []ecs.EntityID) {
	squadEntity := manager.World.NewEntity()
	squadID := squadEntity.GetID()
	squadEntity.AddComponent(squadcore.SquadComponent, &squadcore.SquadData{SquadID: squadID, Name: "Targets"})
	manager.RegisterEntityPosition(squadEntity, coords.LogicalPosition{X: 4, Y: 4})

	var unitIDs []ecs.EntityID
	for i, hp := range hps {
		unit := manager.World.NewEntity()
		unit.AddComponent(squadcore.SquadMemberComponent, &squadcore.SquadMemberData{SquadID: squadID})
		unit.AddComponent(squadcore.GridPositionComponent, &squadcore.GridPositionData{AnchorRow: 0, AnchorCol: i, CellWidth: 1, CellHeight: 1})
		unit.AddComponent(common.AttributeComponent, &common.Attributes{Strength: 10, CurrentHealth: hp, CanAct: true})
		unitIDs = append(unitIDs, unit.GetID())
	}
	return squadID, unitIDs
}

// Bug C20: a unit killed by a spell in a squad that survives is disposed by the
// spell, not left in the squad until the next physical attack.
func TestDamageSpell_DisposesUnitsItKillsInASurvivingSquad(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	squadID, units := spellTestSquad(manager, 3, 100)
	spell := &templates.SpellDefinition{Damage: 20}

	result := &SpellCastResult{}
	applyDamageSpell(spell, []ecs.EntityID{squadID}, result, manager)

	if manager.FindEntityByID(units[0]) != nil {
		t.Error("unit killed by the spell is still in the world")
	}
	if manager.FindEntityByID(units[1]) == nil {
		t.Fatal("surviving unit was disposed")
	}
	if got := len(squadcore.GetUnitIDsInSquad(squadID, manager)); got != 1 {
		t.Errorf("squad has %d units after the spell, want 1", got)
	}
	if len(result.SquadsDestroyed) != 0 {
		t.Errorf("SquadsDestroyed = %v, want none", result.SquadsDestroyed)
	}
	if len(result.AffectedSquadIDs) != 1 {
		t.Errorf("AffectedSquadIDs = %v, want the target squad", result.AffectedSquadIDs)
	}
}

func TestDamageSpell_RemovesADestroyedSquad(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	squadID, units := spellTestSquad(manager, 3, 5)
	spell := &templates.SpellDefinition{Damage: 50}

	result := &SpellCastResult{}
	applyDamageSpell(spell, []ecs.EntityID{squadID}, result, manager)

	if len(result.SquadsDestroyed) != 1 || result.SquadsDestroyed[0] != squadID {
		t.Errorf("SquadsDestroyed = %v, want [%d]", result.SquadsDestroyed, squadID)
	}
	if manager.FindEntityByID(squadID) != nil {
		t.Error("destroyed squad is still in the world")
	}
	for _, id := range units {
		if manager.FindEntityByID(id) != nil {
			t.Errorf("unit %d of the destroyed squad is still in the world", id)
		}
	}
	if got := common.GlobalPositionSystem.GetAllEntityIDsAt(coords.LogicalPosition{X: 4, Y: 4}); len(got) != 0 {
		t.Errorf("destroyed squad still occupies its tile: %v", got)
	}
}
