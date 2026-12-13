package squadcore

import (
	"testing"

	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/squads/unitdefs"

	"github.com/bytearena/ecs"
)

func testTemplate(t *testing.T, name string, width, height int, role string) unitdefs.UnitTemplate {
	t.Helper()
	template, err := unitdefs.CreateUnitTemplates(createTestJSONMonster(name, width, height, role))
	if err != nil {
		t.Fatalf("template %s: %v", name, err)
	}
	return template
}

// cellsOf returns every grid cell the squad's units occupy, and fails on any cell
// outside the grid or claimed twice.
func cellsOf(t *testing.T, squadID ecs.EntityID, manager *common.EntityManager) int {
	t.Helper()
	var seen [SquadGridSize][SquadGridSize]bool
	count := 0
	for _, unitID := range GetUnitIDsInSquad(squadID, manager) {
		pos := common.GetComponentTypeByID[*GridPositionData](manager, unitID, GridPositionComponent)
		for r := pos.AnchorRow; r < pos.AnchorRow+pos.CellHeight; r++ {
			for c := pos.AnchorCol; c < pos.AnchorCol+pos.CellWidth; c++ {
				if r < 0 || c < 0 || r >= SquadGridSize || c >= SquadGridSize {
					t.Errorf("unit %d occupies (%d,%d), outside the grid", unitID, r, c)
					continue
				}
				if seen[r][c] {
					t.Errorf("cell (%d,%d) is occupied by more than one unit", r, c)
				}
				seen[r][c] = true
				count++
			}
		}
	}
	return count
}

// Bug C12: the squad builder used to rebuild attributes from the JSON, dropping
// whatever the caller had set on the template (the leader's Leadership).
func TestCreateSquad_UsesTheTemplateItIsGiven(t *testing.T) {
	manager := setupTestManager(t)
	leader := testTemplate(t, "Captain", 1, 1, "Tank")
	leader.Attributes.Leadership = 20
	leader.Attributes.Strength = 33
	follower := testTemplate(t, "Soldier", 1, 1, "DPS")

	squadID := CreateSquad(manager, SquadSpec{
		Name:     "Test Squad",
		Position: coords.LogicalPosition{X: 4, Y: 7},
		Units: []UnitPlacement{
			{Template: leader, Row: 0, Col: 0, IsLeader: true},
			{Template: follower, Row: 1, Col: 2},
		},
		NoSprites: true,
	})

	leaderID := GetLeaderID(squadID, manager)
	if leaderID == 0 {
		t.Fatal("squad has no leader")
	}
	attr := common.GetComponentTypeByID[*common.Attributes](manager, leaderID, common.AttributeComponent)
	if attr.Leadership != 20 || attr.Strength != 33 {
		t.Errorf("leader attributes = Leadership %d, Strength %d; want 20, 33", attr.Leadership, attr.Strength)
	}
	if attr.CurrentHealth <= 0 {
		t.Errorf("leader HP = %d, want alive", attr.CurrentHealth)
	}

	// The same squad without the override has less capacity.
	plain := testTemplate(t, "Captain", 1, 1, "Tank")
	plainSquad := CreateSquad(manager, SquadSpec{
		Name:      "Plain",
		Units:     []UnitPlacement{{Template: plain, IsLeader: true}},
		NoSprites: true,
	})
	if GetSquadTotalCapacity(squadID, manager) <= GetSquadTotalCapacity(plainSquad, manager) {
		t.Errorf("capacity with Leadership 20 (%v) is not above capacity without (%v)",
			GetSquadTotalCapacity(squadID, manager), GetSquadTotalCapacity(plainSquad, manager))
	}

	// Units stand where the spec says, on the squad's tile, and are real units.
	units := GetUnitIDsInSquad(squadID, manager)
	if len(units) != 2 {
		t.Fatalf("squad has %d units, want 2", len(units))
	}
	for _, unitID := range units {
		entity := manager.FindEntityByID(unitID)
		if pos := common.GetComponentType[*coords.LogicalPosition](entity, common.PositionComponent); pos == nil || pos.X != 4 || pos.Y != 7 {
			t.Errorf("unit %d position = %+v, want (4,7)", unitID, pos)
		}
		if !entity.HasComponent(UnitTypeComponent) || !entity.HasComponent(UnitRoleComponent) || !entity.HasComponent(TargetRowComponent) {
			t.Errorf("unit %d is missing squad components", unitID)
		}
		if entity.HasComponent(common.RenderableComponent) {
			t.Errorf("unit %d has a sprite in a NoSprites squad", unitID)
		}
	}
	follow := common.GetComponentTypeByID[*GridPositionData](manager, units[1], GridPositionComponent)
	if follow.AnchorRow != 1 || follow.AnchorCol != 2 {
		t.Errorf("second unit at (%d,%d), want (1,2)", follow.AnchorRow, follow.AnchorCol)
	}
}

// Bug C13: generated squads used to lose units to slots outside the grid and to
// multi-cell units covering later slots. A layout only accepts what fits, and a
// squad built from it keeps every accepted unit.
func TestSquadLayout_EveryAcceptedUnitIsBuilt(t *testing.T) {
	manager := setupTestManager(t)
	wide := testTemplate(t, "Wagon", 2, 1, "Tank")
	tall := testTemplate(t, "Giant", 1, 2, "DPS")
	big := testTemplate(t, "Ogre", 2, 2, "DPS")
	small := testTemplate(t, "Archer", 1, 1, "Support")

	layout := NewSquadLayout()
	accepted := 0
	for _, template := range []unitdefs.UnitTemplate{big, wide, tall, small, wide, small, small, tall, small, small, small} {
		if layout.Add(template) {
			accepted++
		}
	}
	if accepted < 4 {
		t.Fatalf("layout accepted only %d units", accepted)
	}
	if layout.Len() != accepted {
		t.Errorf("layout holds %d units, accepted %d", layout.Len(), accepted)
	}
	// A full grid refuses more.
	for layout.Add(small) {
		accepted++
	}
	if layout.Add(big) {
		t.Error("a 2x2 unit was accepted into a full grid")
	}

	layout.SetLeader(0, 20)
	squadID := CreateSquad(manager, SquadSpec{Name: "Generated", Units: layout.Units(), NoSprites: true})

	if got := len(GetUnitIDsInSquad(squadID, manager)); got != accepted {
		t.Errorf("squad has %d units, layout accepted %d", got, accepted)
	}
	if cells := cellsOf(t, squadID, manager); cells != SquadGridSize*SquadGridSize {
		t.Errorf("filled layout covers %d cells, want all %d", cells, SquadGridSize*SquadGridSize)
	}
	if GetLeaderID(squadID, manager) == 0 {
		t.Error("generated squad has no leader")
	}
}

func TestSquadLayout_PutsTanksInFrontAndSupportBehind(t *testing.T) {
	layout := NewSquadLayout()
	layout.Add(testTemplate(t, "Healer", 1, 1, "Support"))
	layout.Add(testTemplate(t, "Guard", 1, 1, "Tank"))
	layout.Add(testTemplate(t, "Fighter", 1, 1, "DPS"))

	rows := map[string]int{}
	for _, placement := range layout.Units() {
		rows[placement.Template.UnitType] = placement.Row
	}
	if rows["Guard"] != 0 || rows["Fighter"] != 1 || rows["Healer"] != 2 {
		t.Errorf("rows = %v, want Guard 0, Fighter 1, Healer 2", rows)
	}
}

// Bug C14: placing a multi-cell unit used to check only its anchor cell.
func TestPlaceUnitInSquad_ChecksTheWholeFootprint(t *testing.T) {
	manager := setupTestManager(t)
	squadID := CreateEmptySquad(manager, "Editor Squad")

	leader := testTemplate(t, "Captain", 1, 1, "Tank")
	leader.Attributes.Leadership = 60 // plenty of capacity; this test is about cells
	captain, err := buildUnit(manager, leader, coords.LogicalPosition{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := PlaceUnitInSquad(squadID, captain.GetID(), manager, 1, 1); err != nil {
		t.Fatalf("place captain: %v", err)
	}

	wagon, err := buildUnit(manager, testTemplate(t, "Wagon", 2, 1, "DPS"), coords.LogicalPosition{}, false)
	if err != nil {
		t.Fatal(err)
	}
	wagonID := wagon.GetID()

	if err := PlaceUnitInSquad(squadID, wagonID, manager, 0, 2); err == nil {
		t.Error("placed a 2-wide unit at column 2, hanging off the grid")
	}
	if err := PlaceUnitInSquad(squadID, wagonID, manager, 1, 0); err == nil {
		t.Error("placed a 2-wide unit over an occupied cell")
	}
	if manager.HasComponent(wagonID, SquadMemberComponent) {
		t.Fatal("a rejected placement still added the unit to the squad")
	}
	if err := PlaceUnitInSquad(squadID, wagonID, manager, 0, 0); err != nil {
		t.Fatalf("valid placement rejected: %v", err)
	}
	cellsOf(t, squadID, manager)

	// Moving obeys the same rule.
	if err := MoveUnitInSquad(wagonID, 1, 1, manager); err == nil {
		t.Error("moved a 2-wide unit onto an occupied cell")
	}
	if err := MoveUnitInSquad(wagonID, 2, 1, manager); err != nil {
		t.Errorf("valid move rejected: %v", err)
	}
	cellsOf(t, squadID, manager)
}
