package spells

import (
	"testing"

	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatcore"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/commander"
	"game_main/tactical/powers/progression"
	rstr "game_main/tactical/squads/roster"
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

// ---------------------------------------------------------------------------
// AoE geometry
// ---------------------------------------------------------------------------

func tileSet(tiles []coords.LogicalPosition) map[coords.LogicalPosition]bool {
	set := make(map[coords.LogicalPosition]bool, len(tiles))
	for _, tile := range tiles {
		set[tile] = true
	}
	return set
}

// Bug C7: sizes are the sizes in the data (even dimensions used to round up to odd).
func TestAreaTiles_SizesMatchTheData(t *testing.T) {
	origin := coords.LogicalPosition{X: 20, Y: 20}
	cases := []struct {
		name  string
		shape templates.JSONTargetArea
		want  int
	}{
		{"square 1", templates.JSONTargetArea{Type: "Square", Size: 1}, 1},
		{"square 2", templates.JSONTargetArea{Type: "Square", Size: 2}, 4},
		{"square 3", templates.JSONTargetArea{Type: "Square", Size: 3}, 9},
		{"rectangle 5x2", templates.JSONTargetArea{Type: "Rectangle", Width: 5, Height: 2}, 10},
		{"rectangle 3x4", templates.JSONTargetArea{Type: "Rectangle", Width: 3, Height: 4}, 12},
		{"circle 1", templates.JSONTargetArea{Type: "Circle", Size: 1}, 5},
		{"line 5", templates.JSONTargetArea{Type: "Line", Length: 5}, 5},
	}
	for _, tc := range cases {
		shape := tc.shape
		tiles := AreaTiles(&shape, origin, DefaultShapeDirection)
		if len(tiles) != tc.want || len(tileSet(tiles)) != tc.want {
			t.Errorf("%s: %d tiles (%d distinct), want %d", tc.name, len(tiles), len(tileSet(tiles)), tc.want)
		}
		if !tileSet(tiles)[origin] {
			t.Errorf("%s: area does not contain its origin", tc.name)
		}
	}
	if tiles := AreaTiles(nil, origin, DefaultShapeDirection); len(tiles) != 1 || tiles[0] != origin {
		t.Errorf("nil shape = %v, want just the origin", tiles)
	}
}

// Bug C6: an area at the map edge is clipped; it used to wrap to the far edge,
// and a negative index could reach the tile slice.
func TestAreaTiles_ClippedToTheMap(t *testing.T) {
	width, height := coords.CoordManager.GetDungeonWidth(), coords.CoordManager.GetDungeonHeight()
	if width < 4 || height < 4 {
		t.Skipf("map is %dx%d in this test environment", width, height)
	}
	circle := &templates.JSONTargetArea{Type: "Circle", Size: 2}

	for _, origin := range []coords.LogicalPosition{{X: 0, Y: 0}, {X: width - 1, Y: height - 1}, {X: 0, Y: height - 1}} {
		tiles := AreaTiles(circle, origin, DefaultShapeDirection)
		if len(tiles) == 0 || len(tiles) >= 13 {
			t.Errorf("circle at corner %v has %d tiles, want some but fewer than the full 13", origin, len(tiles))
		}
		for _, tile := range tiles {
			if tile.X < 0 || tile.Y < 0 || tile.X >= width || tile.Y >= height {
				t.Errorf("circle at %v includes off-map tile %v", origin, tile)
			}
			if dx := tile.X - origin.X; dx < -2 || dx > 2 {
				t.Errorf("circle at %v includes %v, which is not near it (wrapped)", origin, tile)
			}
		}
	}

	line := &templates.JSONTargetArea{Type: "Line", Length: 5}
	if tiles := AreaTiles(line, coords.LogicalPosition{X: 1, Y: 5}, DirectionLeft); len(tiles) != 2 {
		t.Errorf("line of 5 running off the left edge from x=1 has %d tiles, want 2", len(tiles))
	}
}

// Bug C24 (geometry half): the facing changes which tiles a line covers.
func TestAreaTiles_LineFollowsItsDirection(t *testing.T) {
	origin := coords.LogicalPosition{X: 20, Y: 20}
	line := &templates.JSONTargetArea{Type: "Line", Length: 3}

	down := tileSet(AreaTiles(line, origin, DirectionDown))
	right := tileSet(AreaTiles(line, origin, DirectionRight))
	if !down[coords.LogicalPosition{X: 20, Y: 22}] || down[coords.LogicalPosition{X: 22, Y: 20}] {
		t.Errorf("line facing down covers %v", down)
	}
	if !right[coords.LogicalPosition{X: 22, Y: 20}] || right[coords.LogicalPosition{X: 20, Y: 22}] {
		t.Errorf("line facing right covers %v", right)
	}

	dir := DefaultShapeDirection
	for i := 0; i < 8; i++ {
		dir = RotateRight(dir)
	}
	if dir != DefaultShapeDirection {
		t.Error("eight right rotations do not return to the start")
	}
	if RotateLeft(RotateRight(DirectionUp)) != DirectionUp {
		t.Error("left does not undo right")
	}
	if !IsDirectional(line) || IsDirectional(&templates.JSONTargetArea{Type: "Circle", Size: 1}) {
		t.Error("IsDirectional is wrong for line/circle")
	}
}

// ---------------------------------------------------------------------------
// Casting rules
// ---------------------------------------------------------------------------

type castFixture struct {
	manager       *common.EntityManager
	turns         *combatcore.TurnManager
	playerFaction ecs.EntityID
	enemyFaction  ecs.EntityID
	caster        ecs.EntityID
	ally          ecs.EntityID
	enemy         ecs.EntityID
}

const (
	testBolt   templates.SpellID = "test_bolt"   // single-target damage
	testWarCry templates.SpellID = "test_warcry" // single-target buff
	testBlast  templates.SpellID = "test_blast"  // area damage
)

func combatSquad(t *testing.T, manager *common.EntityManager, faction ecs.EntityID, pos coords.LogicalPosition) ecs.EntityID {
	t.Helper()
	squadID, _ := spellTestSquad(manager, 40, 40)
	if err := combatstate.AddSquadToFaction(manager, faction, squadID, pos); err != nil {
		t.Fatalf("AddSquadToFaction: %v", err)
	}
	return squadID
}

const testCasterType = "TestMage"

// makeCaster gives a squad a leader whose unit type knows the given spells. What
// a squad can cast is derived from that, not stored on the squad.
func makeCaster(t *testing.T, manager *common.EntityManager, squadID ecs.EntityID, spellIDs ...templates.SpellID) {
	t.Helper()
	if templates.UnitSpellRegistry == nil {
		templates.UnitSpellRegistry = make(map[string][]templates.SpellID)
	}
	templates.UnitSpellRegistry[testCasterType] = spellIDs
	t.Cleanup(func() { delete(templates.UnitSpellRegistry, testCasterType) })

	leader := manager.FindEntityByID(squadcore.GetUnitIDsInSquad(squadID, manager)[0])
	leader.AddComponent(squadcore.LeaderComponent, &squadcore.LeaderData{})
	leader.AddComponent(squadcore.UnitTypeComponent, &squadcore.UnitTypeData{UnitType: testCasterType})
}

func newCastFixture(t *testing.T) *castFixture {
	t.Helper()
	templates.SpellRegistry[testBolt] = &templates.SpellDefinition{
		ID: testBolt, Name: "Bolt", ManaCost: 5, Damage: 12,
		TargetType: templates.TargetSingleSquad, EffectType: templates.EffectDamage,
	}
	templates.SpellRegistry[testWarCry] = &templates.SpellDefinition{
		ID: testWarCry, Name: "War Cry", ManaCost: 5, Duration: 2,
		TargetType: templates.TargetSingleSquad, EffectType: templates.EffectBuff,
		StatModifiers: []templates.SpellStatModifier{{Stat: "strength", Modifier: 3}},
	}
	templates.SpellRegistry[testBlast] = &templates.SpellDefinition{
		ID: testBlast, Name: "Blast", ManaCost: 5, Damage: 12,
		TargetType: templates.TargetAoETile, EffectType: templates.EffectDamage,
		Shape: &templates.JSONTargetArea{Type: "Square", Size: 3},
	}
	t.Cleanup(func() {
		delete(templates.SpellRegistry, testBolt)
		delete(templates.SpellRegistry, testWarCry)
		delete(templates.SpellRegistry, testBlast)
	})

	manager := testfx.NewTestEntityManager()
	f := &castFixture{manager: manager, turns: combatcore.NewTurnManager(manager)}
	f.playerFaction = combatstate.CreateCombatFaction(manager, "Player", true)
	f.enemyFaction = combatstate.CreateCombatFaction(manager, "Enemy", false)
	f.caster = combatSquad(t, manager, f.playerFaction, coords.LogicalPosition{X: 5, Y: 5})
	f.ally = combatSquad(t, manager, f.playerFaction, coords.LogicalPosition{X: 6, Y: 5})
	f.enemy = combatSquad(t, manager, f.enemyFaction, coords.LogicalPosition{X: 12, Y: 12})
	makeCaster(t, manager, f.caster, testBolt, testWarCry, testBlast)
	GiveSquadMana(f.caster, manager, 20, 20)

	if err := f.turns.InitializeCombat([]ecs.EntityID{f.playerFaction, f.enemyFaction}); err != nil {
		t.Fatalf("InitializeCombat: %v", err)
	}
	if f.turns.GetCurrentFaction() != f.playerFaction { // turn order is shuffled
		if err := f.turns.EndTurn(); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *castFixture) mana() int { return GetManaData(f.caster, f.manager).CurrentMana }

func TestExecuteSpellCast_DamageSpellHitsEnemiesOnly(t *testing.T) {
	f := newCastFixture(t)

	if r := ExecuteSpellCast(f.caster, testBolt, SpellTarget{SquadID: f.ally}, f.manager); r.Success {
		t.Fatal("cast a damage spell on a friendly squad")
	}
	if f.mana() != 20 || !combatstate.CanSquadAct(f.caster, f.manager) {
		t.Error("a rejected cast spent mana or used the action")
	}

	r := ExecuteSpellCast(f.caster, testBolt, SpellTarget{SquadID: f.enemy}, f.manager)
	if !r.Success {
		t.Fatalf("cast on an enemy failed: %s", r.ErrorReason)
	}
	if r.TotalDamageDealt == 0 || len(r.AffectedSquadIDs) != 1 || r.AffectedSquadIDs[0] != f.enemy {
		t.Errorf("result = %+v", *r)
	}
	if f.mana() != 15 {
		t.Errorf("mana = %d, want 15", f.mana())
	}
	// The cast is the squad's action: the system marks it, not the caller.
	if combatstate.CanSquadAct(f.caster, f.manager) {
		t.Error("caster can still act after casting")
	}
	if r := ExecuteSpellCast(f.caster, testBolt, SpellTarget{SquadID: f.enemy}, f.manager); r.Success {
		t.Error("cast a second spell in the same turn")
	}
}

// Bug C5: buff spells could only be aimed at enemies.
func TestExecuteSpellCast_BuffSpellAffectsFriendlySquads(t *testing.T) {
	f := newCastFixture(t)

	if r := ExecuteSpellCast(f.caster, testWarCry, SpellTarget{SquadID: f.enemy}, f.manager); r.Success {
		t.Fatal("cast a buff on an enemy squad")
	}

	unitID := squadcore.GetUnitIDsInSquad(f.ally, f.manager)[0]
	attr := common.GetComponentTypeByID[*common.Attributes](f.manager, unitID, common.AttributeComponent)
	before := attr.Strength

	r := ExecuteSpellCast(f.caster, testWarCry, SpellTarget{SquadID: f.ally}, f.manager)
	if !r.Success {
		t.Fatalf("buff on a friendly squad failed: %s", r.ErrorReason)
	}
	if attr.Strength != before+3 {
		t.Errorf("ally strength = %d, want %d", attr.Strength, before+3)
	}
}

func TestExecuteSpellCast_OnlyOnTheCastersTurn(t *testing.T) {
	f := newCastFixture(t)
	if err := f.turns.EndTurn(); err != nil { // now the enemy's turn
		t.Fatal(err)
	}

	r := ExecuteSpellCast(f.caster, testBolt, SpellTarget{SquadID: f.enemy}, f.manager)
	if r.Success {
		t.Fatal("cast a spell during the enemy's turn")
	}
	if f.mana() != 20 {
		t.Errorf("mana = %d after a rejected cast, want 20", f.mana())
	}
}

func TestExecuteSpellCast_AreaSpellFindsItsOwnTargets(t *testing.T) {
	f := newCastFixture(t)

	// Nothing but friendly squads in the area: no valid target, nothing spent.
	miss := ExecuteSpellCast(f.caster, testBlast, SpellTarget{Position: coords.LogicalPosition{X: 5, Y: 5}}, f.manager)
	if miss.Success {
		t.Fatal("area damage spell succeeded with only friendly squads in the area")
	}
	if f.mana() != 20 || !combatstate.CanSquadAct(f.caster, f.manager) {
		t.Error("a cast with no valid target spent mana or used the action")
	}

	// Centred next to the enemy: the 3x3 area covers it.
	hit := ExecuteSpellCast(f.caster, testBlast, SpellTarget{Position: coords.LogicalPosition{X: 11, Y: 11}}, f.manager)
	if !hit.Success {
		t.Fatalf("area cast failed: %s", hit.ErrorReason)
	}
	if len(hit.AffectedSquadIDs) != 1 || hit.AffectedSquadIDs[0] != f.enemy {
		t.Errorf("affected squads = %v, want the enemy", hit.AffectedSquadIDs)
	}
	if len(hit.AffectedTiles) != 9 {
		t.Errorf("affected tiles = %d, want 9", len(hit.AffectedTiles))
	}
}

func TestExecuteSpellCast_RejectsWhatTheCasterCannotDo(t *testing.T) {
	f := newCastFixture(t)

	if r := ExecuteSpellCast(f.ally, testBolt, SpellTarget{SquadID: f.enemy}, f.manager); r.Success {
		t.Error("a squad whose leader knows no spells cast a spell")
	}
	if r := ExecuteSpellCast(f.caster, "no_such_spell", SpellTarget{SquadID: f.enemy}, f.manager); r.Success {
		t.Error("cast an unknown spell")
	}
	GetManaData(f.caster, f.manager).CurrentMana = 2
	if r := ExecuteSpellCast(f.caster, testBolt, SpellTarget{SquadID: f.enemy}, f.manager); r.Success {
		t.Error("cast without enough mana")
	}
}

// Decision D12: a cone is a widening wedge, not a line.
func TestAreaTiles_ConeWidens(t *testing.T) {
	origin := coords.LogicalPosition{X: 20, Y: 20}
	cone := &templates.JSONTargetArea{Type: "Cone", Length: 3}

	for dir := DirectionUp; dir < directionCount; dir++ {
		tiles := AreaTiles(cone, origin, dir)
		set := tileSet(tiles)
		if len(tiles) != 9 || len(set) != 9 {
			t.Errorf("direction %d: %d tiles (%d distinct), want 9", dir, len(tiles), len(set))
		}
		if !set[origin] {
			t.Errorf("direction %d: cone does not start at its origin", dir)
		}
		for tile := range set {
			if tile.ChebyshevDistance(&origin) > 2 {
				t.Errorf("direction %d: tile %v is beyond the cone's length", dir, tile)
			}
		}
	}

	// Facing down: 1 tile, then 3, then 5.
	down := tileSet(AreaTiles(cone, origin, DirectionDown))
	rows := map[int]int{}
	for tile := range down {
		rows[tile.Y-origin.Y]++
	}
	if rows[0] != 1 || rows[1] != 3 || rows[2] != 5 {
		t.Errorf("cone facing down has rows %v, want 1, 3, 5", rows)
	}
	if down[coords.LogicalPosition{X: 20, Y: 19}] {
		t.Error("cone facing down covers a tile behind its origin")
	}

	// It is no longer the same as a line.
	line := &templates.JSONTargetArea{Type: "Line", Length: 3}
	if len(AreaTiles(line, origin, DirectionDown)) == len(AreaTiles(cone, origin, DirectionDown)) {
		t.Error("cone and line cover the same number of tiles")
	}
}

// Bug C18: the spell list used to be a snapshot taken when the squad was created.
// Unlocking a spell later, or forming a squad later, never changed it.
func TestSquadSpells_FollowLeaderAndUnlocks(t *testing.T) {
	f := newCastFixture(t)

	// No commander owns the squad: it can cast everything its leader knows.
	if got := GetSquadSpellIDs(f.caster, f.manager); len(got) != 3 {
		t.Fatalf("unowned squad can cast %v, want all 3 leader spells", got)
	}

	// Owned by a commander with a progression library: only unlocked spells.
	commanderEntity := f.manager.World.NewEntity()
	commanderEntity.AddComponent(commander.CommanderComponent, &commander.CommanderData{})
	library := &progression.ProgressionData{}
	commanderEntity.AddComponent(progression.ProgressionComponent, library)
	squads := rstr.NewSquadRoster(5)
	commanderEntity.AddComponent(rstr.SquadRosterComponent, squads)
	if err := squads.AddSquad(f.caster); err != nil {
		t.Fatal(err)
	}
	commanderID := commanderEntity.GetID()

	if got := GetSquadSpellIDs(f.caster, f.manager); len(got) != 0 {
		t.Fatalf("squad can cast %v before its commander unlocked anything", got)
	}
	if r := ExecuteSpellCast(f.caster, testBolt, SpellTarget{SquadID: f.enemy}, f.manager); r.Success {
		t.Fatal("cast a spell the commander has not unlocked")
	}

	library.ArcanaPoints = 100
	if err := progression.UnlockSpell(commanderID, testBolt, f.manager); err != nil {
		t.Fatalf("UnlockSpell: %v", err)
	}
	// The existing squad sees the new spell with no further step.
	if got := GetSquadSpellIDs(f.caster, f.manager); len(got) != 1 || got[0] != testBolt {
		t.Fatalf("after unlocking: %v, want [%s]", got, testBolt)
	}
	if !CanSquadCastSpell(f.caster, testBolt, f.manager) || CanSquadCastSpell(f.caster, testBlast, f.manager) {
		t.Error("CanSquadCastSpell disagrees with the unlocks")
	}
	if r := ExecuteSpellCast(f.caster, testBolt, SpellTarget{SquadID: f.enemy}, f.manager); !r.Success {
		t.Errorf("cast after unlocking failed: %s", r.ErrorReason)
	}

	// A squad whose leader knows no spells has none, and gets no mana pool.
	if got := GetSquadSpellIDs(f.ally, f.manager); len(got) != 0 {
		t.Errorf("non-caster squad has spells %v", got)
	}
	EnsureSquadMana(f.ally, f.manager)
	if GetManaData(f.ally, f.manager) != nil {
		t.Error("a squad that cannot cast was given mana")
	}
	// EnsureSquadMana never touches an existing pool.
	GetManaData(f.caster, f.manager).CurrentMana = 3
	EnsureSquadMana(f.caster, f.manager)
	if GetManaData(f.caster, f.manager).CurrentMana != 3 {
		t.Error("EnsureSquadMana reset an existing mana pool")
	}
}
