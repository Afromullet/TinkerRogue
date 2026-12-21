// Round-trip save/load tests for the individual save chunks.
//
// These exercise each SaveChunk at the chunk level (Save -> Load -> RemapIDs into
// a fresh EntityManager) rather than through the full SaveGame/LoadGame file path.
// Chunk-level round-trips avoid the on-disk file, the checksum, and — crucially —
// the map/commander chunks' Load-time asset loading (ebiten tile/commander images),
// which is not available in headless `go test`. For those two image-dependent chunks
// only the deterministic Save serialization is asserted.
//
// Ordering note: testing.NewTestEntityManager() rebinds the global ECS component
// pointers (common.PositionComponent, etc.) to the manager it creates. Each test
// therefore builds and Saves the source world (em1) BEFORE constructing the target
// world (em2), so Save queries the correct manager.
package chunks_test

import (
	"encoding/json"
	"testing"

	"game_main/campaign/raid"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/setup/savesystem"
	"game_main/setup/savesystem/chunks"
	"game_main/tactical/commander"
	"game_main/tactical/powers/artifacts"
	"game_main/tactical/powers/progression"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"
	testfx "game_main/testing"
	"game_main/world/worldmapcore"

	"github.com/bytearena/ecs"
)

// --- Player chunk ---

func TestRoundTrip_PlayerChunk(t *testing.T) {
	em1 := testfx.NewTestEntityManager()

	player := em1.World.NewEntity()
	attrs := common.NewAttributes(12, 8, 4, 6, 3, 5)
	player.
		AddComponent(common.PlayerComponent, &common.Player{}).
		AddComponent(common.AttributeComponent, &attrs).
		AddComponent(common.ResourceStockpileComponent, &common.ResourceStockpile{Gold: 100, Iron: 50, Wood: 30, Stone: 20}).
		AddComponent(rstr.UnitRosterComponent, rstr.NewUnitRoster(25))
	em1.RegisterEntityPosition(player, coords.LogicalPosition{X: 7, Y: 9})
	common.PlayerTag = ecs.BuildTag(common.PlayerComponent, common.PositionComponent)

	chunk := &chunks.PlayerChunk{}
	data, err := chunk.Save(em1)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if data == nil {
		t.Fatal("Save returned nil data for a populated player")
	}

	em2 := testfx.NewTestEntityManager()
	idMap := savesystem.NewEntityIDMap()
	if err := chunk.Load(em2, data, idMap); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := chunk.RemapIDs(em2, idMap); err != nil {
		t.Fatalf("RemapIDs: %v", err)
	}

	results := em2.World.Query(common.PlayerTag)
	if len(results) != 1 {
		t.Fatalf("want exactly 1 player after load, got %d", len(results))
	}
	e := results[0].Entity

	res := common.GetComponentType[*common.ResourceStockpile](e, common.ResourceStockpileComponent)
	if res == nil || res.Gold != 100 || res.Iron != 50 || res.Wood != 30 || res.Stone != 20 {
		t.Errorf("resources = %+v, want {Gold:100 Iron:50 Wood:30 Stone:20}", res)
	}
	pos := common.GetComponentType[*coords.LogicalPosition](e, common.PositionComponent)
	if pos == nil || pos.X != 7 || pos.Y != 9 {
		t.Errorf("position = %+v, want (7,9)", pos)
	}
	ros := common.GetComponentType[*rstr.UnitRoster](e, rstr.UnitRosterComponent)
	if ros == nil || ros.MaxUnits != 25 {
		t.Errorf("roster MaxUnits = %v, want 25", ros)
	}
	at := common.GetComponentType[*common.Attributes](e, common.AttributeComponent)
	if at == nil || at.Strength != 12 {
		t.Errorf("attributes Strength = %v, want 12", at)
	}
}

// Bugs S1 and S5: every owned unit must come back on load. Units in a squad are
// restored by the squad chunk and units outside squads by the player chunk, and
// the loaded roster needs no rebuilding before units can be assigned.
func TestRoundTrip_UnitRoster_SquadAndReserveUnits(t *testing.T) {
	em1 := testfx.NewTestEntityManager()

	roster := rstr.NewUnitRoster(25)
	player := em1.World.NewEntity()
	attrs := common.NewAttributes(12, 8, 4, 6, 3, 5)
	player.
		AddComponent(common.PlayerComponent, &common.Player{}).
		AddComponent(common.AttributeComponent, &attrs).
		AddComponent(common.ResourceStockpileComponent, &common.ResourceStockpile{}).
		AddComponent(rstr.UnitRosterComponent, roster)
	em1.RegisterEntityPosition(player, coords.LogicalPosition{X: 1, Y: 1})
	common.PlayerTag = ecs.BuildTag(common.PlayerComponent, common.PositionComponent)

	squadID := buildSquadWithMembers(em1, "Vanguard", coords.LogicalPosition{X: 2, Y: 3}, 2)
	if err := rstr.RegisterSquadUnitsInRoster(roster, squadID, em1); err != nil {
		t.Fatal(err)
	}

	reserveAttrs := common.NewAttributes(9, 9, 0, 0, 1, 1)
	reserveAttrs.MovementSpeed = 6
	reserve := em1.World.NewEntity()
	reserve.
		AddComponent(common.NameComponent, &common.Name{NameStr: "Benched Archer"}).
		AddComponent(common.AttributeComponent, &reserveAttrs).
		AddComponent(squadcore.UnitTypeComponent, &squadcore.UnitTypeData{UnitType: "Archer"}).
		AddComponent(squadcore.GridPositionComponent, &squadcore.GridPositionData{CellWidth: 1, CellHeight: 1}).
		AddComponent(squadcore.UnitRoleComponent, &squadcore.UnitRoleData{Role: unitdefs.RoleDPS})
	if err := roster.AddUnit(reserve.GetID()); err != nil {
		t.Fatal(err)
	}

	playerChunk, squadChunk := &chunks.PlayerChunk{}, &chunks.SquadChunk{}
	playerData, err := playerChunk.Save(em1)
	if err != nil {
		t.Fatalf("player Save: %v", err)
	}
	squadData, err := squadChunk.Save(em1)
	if err != nil {
		t.Fatalf("squad Save: %v", err)
	}

	em2 := testfx.NewTestEntityManager()
	idMap := savesystem.NewEntityIDMap()
	if err := playerChunk.Load(em2, playerData, idMap); err != nil {
		t.Fatalf("player Load: %v", err)
	}
	if err := squadChunk.Load(em2, squadData, idMap); err != nil {
		t.Fatalf("squad Load: %v", err)
	}
	if err := playerChunk.RemapIDs(em2, idMap); err != nil {
		t.Fatalf("player RemapIDs: %v", err)
	}

	loaded := common.GetComponentType[*rstr.UnitRoster](em2.World.Query(common.PlayerTag)[0].Entity, rstr.UnitRosterComponent)
	if loaded == nil || len(loaded.UnitIDs) != 3 {
		t.Fatalf("loaded roster = %+v, want 3 owned units", loaded)
	}
	for _, id := range loaded.UnitIDs {
		if id == 0 || em2.FindEntityByID(id) == nil {
			t.Errorf("owned unit %d does not exist after load", id)
		}
	}

	available := loaded.GetAvailableUnitDetails(em2)
	if len(available) != 1 || available[0].Name != "Benched Archer" || available[0].TemplateName != "Archer" {
		t.Fatalf("available units after load = %+v, want the one benched archer", available)
	}
	benched := common.GetComponentTypeByID[*common.Attributes](em2, available[0].ID, common.AttributeComponent)
	if benched == nil || benched.MovementSpeed != 6 {
		t.Errorf("benched unit attributes = %+v, want movement speed 6", benched)
	}
	if owned, free := loaded.CountByType("Archer", em2); owned != 1 || free != 1 {
		t.Errorf("archers = %d owned, %d available; want 1, 1", owned, free)
	}
}

// A save written before units outside squads were stored: their IDs cannot be
// resolved and are dropped, not kept as unit 0.
func TestRoundTrip_UnitRoster_LegacyFormat(t *testing.T) {
	em1 := testfx.NewTestEntityManager()
	squadID := buildSquadWithMembers(em1, "Vanguard", coords.LogicalPosition{X: 2, Y: 3}, 2)
	memberIDs := squadcore.GetUnitIDsInSquad(squadID, em1)
	squadData, err := (&chunks.SquadChunk{}).Save(em1)
	if err != nil {
		t.Fatal(err)
	}

	legacyPlayer, err := json.Marshal(map[string]any{
		"entityID": 9000,
		"unitRoster": map[string]any{
			"maxUnits": 10,
			"entries": []map[string]any{
				{"unitType": "Unit", "totalOwned": 3, "unitEntities": []ecs.EntityID{memberIDs[0], memberIDs[1], 7777},
					"unitsInSquads": map[string]int{}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	em2 := testfx.NewTestEntityManager()
	common.PlayerTag = ecs.BuildTag(common.PlayerComponent, common.PositionComponent)
	idMap := savesystem.NewEntityIDMap()
	playerChunk := &chunks.PlayerChunk{}
	if err := playerChunk.Load(em2, legacyPlayer, idMap); err != nil {
		t.Fatalf("player Load: %v", err)
	}
	if err := (&chunks.SquadChunk{}).Load(em2, squadData, idMap); err != nil {
		t.Fatalf("squad Load: %v", err)
	}
	if err := playerChunk.RemapIDs(em2, idMap); err != nil {
		t.Fatalf("RemapIDs: %v", err)
	}

	loaded := common.GetComponentType[*rstr.UnitRoster](em2.World.Query(common.PlayerTag)[0].Entity, rstr.UnitRosterComponent)
	if loaded == nil || len(loaded.UnitIDs) != 2 {
		t.Fatalf("loaded roster = %+v, want the 2 squad units (the unsaved one dropped)", loaded)
	}
	for _, id := range loaded.UnitIDs {
		if em2.FindEntityByID(id) == nil {
			t.Errorf("owned unit %d does not exist after load", id)
		}
	}
}

// --- Squad chunk ---

func TestRoundTrip_SquadChunk(t *testing.T) {
	em1 := testfx.NewTestEntityManager()

	// Build the squad and its members directly (CreateSquadFromTemplate skips units
	// whose creature image can't be loaded, which is the case in headless tests).
	squadID := buildSquadWithMembers(em1, "Vanguard", coords.LogicalPosition{X: 2, Y: 3}, 2)
	sd := common.GetComponentTypeByID[*squadcore.SquadData](em1, squadID, squadcore.SquadComponent)
	if sd == nil {
		t.Fatal("squad was not created")
	}
	wantMembers := len(squadcore.GetUnitIDsInSquad(squadID, em1))
	if wantMembers != 2 {
		t.Fatalf("expected 2 squad members, got %d", wantMembers)
	}

	chunk := &chunks.SquadChunk{}
	data, err := chunk.Save(em1)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if data == nil {
		t.Fatal("Save returned nil data for a populated squad")
	}

	em2 := testfx.NewTestEntityManager()
	idMap := savesystem.NewEntityIDMap()
	if err := chunk.Load(em2, data, idMap); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := chunk.RemapIDs(em2, idMap); err != nil {
		t.Fatalf("RemapIDs: %v", err)
	}

	results := em2.World.Query(squadcore.SquadTag)
	if len(results) != 1 {
		t.Fatalf("want exactly 1 squad after load, got %d", len(results))
	}
	e := results[0].Entity
	lsd := common.GetComponentType[*squadcore.SquadData](e, squadcore.SquadComponent)
	if lsd == nil {
		t.Fatal("loaded squad missing SquadData")
	}
	if lsd.Name != "Vanguard" {
		t.Errorf("squad Name = %q, want Vanguard", lsd.Name)
	}
	if gotMembers := len(squadcore.GetUnitIDsInSquad(e.GetID(), em2)); gotMembers != wantMembers {
		t.Errorf("member count = %d, want %d", gotMembers, wantMembers)
	}
}

// Movement speed and attack range live only in Attributes. They must survive a
// round trip, and saves written when they were separate member-level fields must
// still load with the values combat used.
func TestRoundTrip_SquadChunk_SpeedAndRange(t *testing.T) {
	em1 := testfx.NewTestEntityManager()
	squadID := buildSquadWithMembers(em1, "Scouts", coords.LogicalPosition{X: 1, Y: 1}, 1)
	unitID := squadcore.GetUnitIDsInSquad(squadID, em1)[0]
	attr := common.GetComponentTypeByID[*common.Attributes](em1, unitID, common.AttributeComponent)
	attr.MovementSpeed = 6
	attr.AttackRange = 4

	chunk := &chunks.SquadChunk{}
	data, err := chunk.Save(em1)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	// An old save: defaults in the attribute block, real values on the member.
	var legacy map[string]any
	if err := json.Unmarshal(data, &legacy); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	member := legacy["squads"].([]any)[0].(map[string]any)["members"].([]any)[0].(map[string]any)
	if _, ok := member["movementSpeed"]; ok {
		t.Error("new saves should not write the member-level movementSpeed")
	}
	member["movementSpeed"] = 7
	member["attackRange"] = 5
	member["attributes"].(map[string]any)["movementSpeed"] = 3
	member["attributes"].(map[string]any)["attackRange"] = 1
	legacyData, err := json.Marshal(legacy)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	for _, tc := range []struct {
		name               string
		data               json.RawMessage
		wantSpeed, wantRng int
	}{
		{"current", data, 6, 4},
		{"legacy", legacyData, 7, 5},
	} {
		em2 := testfx.NewTestEntityManager()
		if err := chunk.Load(em2, tc.data, savesystem.NewEntityIDMap()); err != nil {
			t.Fatalf("%s: Load: %v", tc.name, err)
		}
		loadedSquad := em2.World.Query(squadcore.SquadTag)[0].Entity.GetID()
		if got := squadcore.GetSquadMovementSpeed(loadedSquad, em2); got != tc.wantSpeed {
			t.Errorf("%s: speed = %d, want %d", tc.name, got, tc.wantSpeed)
		}
		if got := squadcore.GetSquadAttackRange(loadedSquad, em2); got != tc.wantRng {
			t.Errorf("%s: range = %d, want %d", tc.name, got, tc.wantRng)
		}
	}
}

// --- Gear chunk (depends on the player chunk creating the owner entity) ---

func TestRoundTrip_GearChunk(t *testing.T) {
	em1 := testfx.NewTestEntityManager()

	player := em1.World.NewEntity()
	player.AddComponent(common.PlayerComponent, &common.Player{})
	inv := artifacts.NewArtifactInventory(4)
	inv.Owned["flame_ring"] = 2
	inv.Owned["iron_charm"] = 1
	player.AddComponent(artifacts.ArtifactInventoryComponent, inv)
	em1.RegisterEntityPosition(player, coords.LogicalPosition{X: 1, Y: 1})
	common.PlayerTag = ecs.BuildTag(common.PlayerComponent, common.PositionComponent)

	// One squad carries a flame_ring. That fact is saved once, with the squad.
	squadID := buildSquadWithMembers(em1, "Vanguard", coords.LogicalPosition{X: 2, Y: 3}, 1)
	em1.FindEntityByID(squadID).AddComponent(artifacts.EquipmentComponent, &artifacts.EquipmentData{
		EquippedArtifacts: []string{"flame_ring"}, MaxSlots: 2,
	})

	playerChunk, squadChunk, gearChunk := &chunks.PlayerChunk{}, &chunks.SquadChunk{}, &chunks.GearChunk{}
	playerData, err := playerChunk.Save(em1)
	if err != nil {
		t.Fatalf("player Save: %v", err)
	}
	squadData, err := squadChunk.Save(em1)
	if err != nil {
		t.Fatalf("squad Save: %v", err)
	}
	gearData, err := gearChunk.Save(em1)
	if err != nil {
		t.Fatalf("gear Save: %v", err)
	}
	if gearData == nil {
		t.Fatal("gear Save returned nil data")
	}

	// The same inventory as an older save wrote it: one entry per copy, each
	// naming the squad that carried it.
	var legacy map[string]any
	if err := json.Unmarshal(gearData, &legacy); err != nil {
		t.Fatal(err)
	}
	legacyInv := legacy["inventory"].(map[string]any)
	delete(legacyInv, "owned")
	legacyInv["ownedArtifacts"] = map[string]any{
		"flame_ring": []map[string]any{{"equippedOn": squadID}, {"equippedOn": 0}},
		"iron_charm": []map[string]any{{"equippedOn": 0}},
	}
	legacyData, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		gear json.RawMessage
	}{{"current", gearData}, {"legacy", legacyData}} {
		em2 := testfx.NewTestEntityManager()
		idMap := savesystem.NewEntityIDMap()
		// Player and squads must load first so the owners exist and are in idMap.
		if err := playerChunk.Load(em2, playerData, idMap); err != nil {
			t.Fatalf("%s: player Load: %v", tc.name, err)
		}
		if err := squadChunk.Load(em2, squadData, idMap); err != nil {
			t.Fatalf("%s: squad Load: %v", tc.name, err)
		}
		if err := gearChunk.Load(em2, tc.gear, idMap); err != nil {
			t.Fatalf("%s: gear Load: %v", tc.name, err)
		}
		if err := playerChunk.RemapIDs(em2, idMap); err != nil {
			t.Fatalf("%s: player RemapIDs: %v", tc.name, err)
		}
		if err := gearChunk.RemapIDs(em2, idMap); err != nil {
			t.Fatalf("%s: gear RemapIDs: %v", tc.name, err)
		}

		results := em2.World.Query(common.PlayerTag)
		if len(results) != 1 {
			t.Fatalf("%s: want exactly 1 player after load, got %d", tc.name, len(results))
		}
		loadedInv := common.GetComponentType[*artifacts.ArtifactInventoryData](results[0].Entity, artifacts.ArtifactInventoryComponent)
		if loadedInv == nil {
			t.Fatalf("%s: loaded player missing artifact inventory", tc.name)
		}
		if loadedInv.MaxArtifacts != 4 {
			t.Errorf("%s: MaxArtifacts = %d, want 4", tc.name, loadedInv.MaxArtifacts)
		}
		if loadedInv.Owned["flame_ring"] != 2 || loadedInv.Owned["iron_charm"] != 1 {
			t.Errorf("%s: owned = %v, want flame_ring 2, iron_charm 1", tc.name, loadedInv.Owned)
		}

		carriers := artifacts.SquadsCarrying("flame_ring", em2)
		if len(carriers) != 1 {
			t.Fatalf("%s: squads carrying flame_ring = %v, want one", tc.name, carriers)
		}
		// One copy carried, one free; the charm is free.
		if !artifacts.IsArtifactAvailable(loadedInv, "flame_ring", em2) || !artifacts.IsArtifactAvailable(loadedInv, "iron_charm", em2) {
			t.Errorf("%s: availability after load is wrong", tc.name)
		}
		instances := artifacts.GetAllInstances(loadedInv, em2)
		if len(instances) != 3 || instances[0].EquippedOn != carriers[0] || instances[1].EquippedOn != 0 {
			t.Errorf("%s: instances = %+v", tc.name, instances)
		}
	}
}

// --- Progression chunk ---
//
// The progression chunk re-attaches ProgressionData to commanders created by the
// commander chunk. Because the commander chunk's Load reconstructs an image asset
// (unavailable headlessly), this test stands in a commander via CreateCommander
// (which takes a nil image) in both managers and wires the old->new mapping into
// idMap directly, isolating the progression chunk's own Save/Load/RemapIDs logic.
func TestRoundTrip_ProgressionChunk(t *testing.T) {
	em1 := testfx.NewTestEntityManager()

	cmdID := commander.CreateCommander(em1, "Aldric", coords.LogicalPosition{X: 3, Y: 4}, 5, 8, nil)
	prog := common.GetComponentTypeByID[*progression.ProgressionData](em1, cmdID, progression.ProgressionComponent)
	if prog == nil {
		t.Fatal("commander missing ProgressionData")
	}
	prog.ArcanaPoints = 30
	prog.SkillPoints = 12
	prog.UnlockedSpellIDs = []string{"fireball", "heal"}
	prog.UnlockedPerkIDs = []string{"tough"}

	chunk := &chunks.ProgressionChunk{}
	data, err := chunk.Save(em1)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if data == nil {
		t.Fatal("Save returned nil data for a commander with progression")
	}

	em2 := testfx.NewTestEntityManager()
	newCmdID := commander.CreateCommander(em2, "Aldric", coords.LogicalPosition{X: 3, Y: 4}, 5, 8, nil)
	idMap := savesystem.NewEntityIDMap()
	idMap.Register(cmdID, newCmdID) // stand in for the commander chunk's mapping

	if err := chunk.Load(em2, data, idMap); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := chunk.RemapIDs(em2, idMap); err != nil {
		t.Fatalf("RemapIDs: %v", err)
	}

	loaded := common.GetComponentTypeByID[*progression.ProgressionData](em2, newCmdID, progression.ProgressionComponent)
	if loaded == nil {
		t.Fatal("loaded commander missing ProgressionData")
	}
	if loaded.ArcanaPoints != 30 || loaded.SkillPoints != 12 {
		t.Errorf("points = {Arcana:%d Skill:%d}, want {30 12}", loaded.ArcanaPoints, loaded.SkillPoints)
	}
	if len(loaded.UnlockedSpellIDs) != 2 || len(loaded.UnlockedPerkIDs) != 1 {
		t.Errorf("unlocked spells=%v perks=%v, want 2 spells / 1 perk", loaded.UnlockedSpellIDs, loaded.UnlockedPerkIDs)
	}
}

// --- Raid chunk ---

func TestRoundTrip_RaidChunk(t *testing.T) {
	em1 := testfx.NewTestEntityManager()

	raidEntity := em1.World.NewEntity()
	raidEntity.AddComponent(raid.RaidStateComponent, &raid.RaidStateData{
		CurrentFloor: 2,
		TotalFloors:  5,
		Status:       raid.RaidStatus(1),
	})

	chunk := &chunks.RaidChunk{}
	data, err := chunk.Save(em1)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if data == nil {
		t.Fatal("Save returned nil data for an active raid")
	}

	em2 := testfx.NewTestEntityManager()
	idMap := savesystem.NewEntityIDMap()
	if err := chunk.Load(em2, data, idMap); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := chunk.RemapIDs(em2, idMap); err != nil {
		t.Fatalf("RemapIDs: %v", err)
	}

	results := em2.World.Query(raid.RaidStateTag)
	if len(results) != 1 {
		t.Fatalf("want exactly 1 raid state after load, got %d", len(results))
	}
	rs := common.GetComponentType[*raid.RaidStateData](results[0].Entity, raid.RaidStateComponent)
	if rs == nil || rs.CurrentFloor != 2 || rs.TotalFloors != 5 || rs.Status != raid.RaidStatus(1) {
		t.Errorf("raid state = %+v, want {CurrentFloor:2 TotalFloors:5 Status:1}", rs)
	}
}

func TestRoundTrip_RaidChunk_NoActiveRaid(t *testing.T) {
	em1 := testfx.NewTestEntityManager()

	chunk := &chunks.RaidChunk{}
	data, err := chunk.Save(em1)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	em2 := testfx.NewTestEntityManager()
	idMap := savesystem.NewEntityIDMap()
	if data != nil {
		if err := chunk.Load(em2, data, idMap); err != nil {
			t.Fatalf("Load: %v", err)
		}
	}
	if got := len(em2.World.Query(raid.RaidStateTag)); got != 0 {
		t.Errorf("want 0 raid states with no active raid, got %d", got)
	}
}

// --- Commander chunk (Save-side only; Load needs an image asset) ---

func TestRoundTrip_CommanderChunk_Save(t *testing.T) {
	em1 := testfx.NewTestEntityManager()
	commander.CreateCommander(em1, "Aldric", coords.LogicalPosition{X: 3, Y: 4}, 5, 8, nil)

	chunk := &chunks.CommanderChunk{}
	data, err := chunk.Save(em1)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if data == nil {
		t.Fatal("Save returned nil data for a populated commander")
	}

	var parsed struct {
		Commanders []struct {
			Name        string `json:"name"`
			IsActive    bool   `json:"isActive"`
			ActionState *struct {
				MovementRemaining int `json:"movementRemaining"`
			} `json:"actionState"`
			SquadRoster *struct {
				MaxSquads int `json:"maxSquads"`
			} `json:"squadRoster"`
		} `json:"commanders"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal saved commander data: %v", err)
	}
	if len(parsed.Commanders) != 1 {
		t.Fatalf("want 1 saved commander, got %d", len(parsed.Commanders))
	}
	c := parsed.Commanders[0]
	if c.Name != "Aldric" || !c.IsActive {
		t.Errorf("commander = {Name:%q IsActive:%v}, want {Aldric true}", c.Name, c.IsActive)
	}
	if c.ActionState == nil || c.ActionState.MovementRemaining != 5 {
		t.Errorf("actionState = %+v, want MovementRemaining 5", c.ActionState)
	}
	if c.SquadRoster == nil || c.SquadRoster.MaxSquads != 8 {
		t.Errorf("squadRoster = %+v, want MaxSquads 8", c.SquadRoster)
	}
}

// --- Map chunk (Save-side only; Load reconstructs tile images from disk) ---

func TestRoundTrip_MapChunk_Save(t *testing.T) {
	floor := worldmapcore.NewTile(0, 0, coords.LogicalPosition{X: 0, Y: 0}, false, nil, worldmapcore.FLOOR)
	wall := worldmapcore.NewTile(coords.ScreenInfo.TileSize, 0, coords.LogicalPosition{X: 1, Y: 0}, true, nil, worldmapcore.WALL)
	gm := worldmapcore.NewGameMapFromParts(2, 1, worldmapcore.GenerationResult{
		Tiles: []*worldmapcore.Tile{&floor, &wall},
	})

	// The map chunk's Save path does not touch ECS entities, but Save takes an
	// *EntityManager, so provide a fresh one.
	chunk := &chunks.MapChunk{GameMap: &gm}
	data, err := chunk.Save(testfx.NewTestEntityManager())
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if data == nil {
		t.Fatal("Save returned nil map data")
	}

	var parsed struct {
		Width  int `json:"width"`
		Height int `json:"height"`
		Tiles  []struct {
			X        int  `json:"x"`
			Y        int  `json:"y"`
			TileType int  `json:"type"`
			Blocked  bool `json:"blocked"`
		} `json:"tiles"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal saved map data: %v", err)
	}
	if parsed.Width != coords.ScreenInfo.DungeonWidth || parsed.Height != coords.ScreenInfo.DungeonHeight {
		t.Errorf("dims = %dx%d, want %dx%d", parsed.Width, parsed.Height, coords.ScreenInfo.DungeonWidth, coords.ScreenInfo.DungeonHeight)
	}
	if len(parsed.Tiles) != 2 {
		t.Fatalf("saved tiles = %d, want 2", len(parsed.Tiles))
	}
	var sawFloor, sawWall bool
	for _, tile := range parsed.Tiles {
		if tile.TileType == int(worldmapcore.FLOOR) && !tile.Blocked {
			sawFloor = true
		}
		if tile.TileType == int(worldmapcore.WALL) && tile.Blocked {
			sawWall = true
		}
	}
	if !sawFloor || !sawWall {
		t.Errorf("tiles missing expected floor/wall (sawFloor=%v sawWall=%v)", sawFloor, sawWall)
	}
}

// --- helpers ---

// buildSquadWithMembers creates a squad entity plus memberCount member units with
// the components the squad chunk serializes, without going through the asset-loading
// CreateSquadFromTemplate path. Returns the new squad ID.
func buildSquadWithMembers(em *common.EntityManager, name string, pos coords.LogicalPosition, memberCount int) ecs.EntityID {
	squadEntity := em.World.NewEntity()
	squadID := squadEntity.GetID()
	squadEntity.AddComponent(squadcore.SquadComponent, &squadcore.SquadData{
		SquadID: squadID,
		Name:    name,
	})
	squadEntity.AddComponent(common.PositionComponent, &pos)

	for i := 0; i < memberCount; i++ {
		member := em.World.NewEntity()
		attrs := common.NewAttributes(6, 6, 0, 0, 1, 1)
		member.
			AddComponent(squadcore.SquadMemberComponent, &squadcore.SquadMemberData{SquadID: squadID}).
			AddComponent(common.NameComponent, &common.Name{NameStr: "Unit"}).
			AddComponent(common.AttributeComponent, &attrs).
			AddComponent(squadcore.GridPositionComponent, &squadcore.GridPositionData{
				AnchorRow: i, AnchorCol: 0, CellWidth: 1, CellHeight: 1,
			}).
			AddComponent(squadcore.UnitRoleComponent, &squadcore.UnitRoleData{Role: unitdefs.RoleTank})
	}

	return squadID
}
