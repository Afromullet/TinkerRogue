package encounter

import (
	"os"
	"testing"

	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/garrison"
	"game_main/campaign/overworld/threat"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/mind/combatlifecycle"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"
	"game_main/templates"
	testfx "game_main/testing"

	"github.com/bytearena/ecs"
)

// TestMain loads the real game data: threat nodes are built from the node
// registry and squads from the unit templates.
func TestMain(m *testing.M) {
	testfx.UseRealAssets()
	if err := templates.ReadGameData(); err != nil {
		panic(err)
	}
	if err := unitdefs.InitUnitTemplatesFromJSON(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// newSquadOfSize builds a squad of single-cell units.
func newSquadOfSize(t *testing.T, manager *common.EntityManager, name string, size int) ecs.EntityID {
	t.Helper()
	var template *unitdefs.UnitTemplate
	for i := range unitdefs.Units {
		if unitdefs.Units[i].GridWidth <= 1 && unitdefs.Units[i].GridHeight <= 1 {
			template = &unitdefs.Units[i]
			break
		}
	}
	if template == nil {
		t.Fatal("no single-cell unit template in the game data")
	}
	layout := squadcore.NewSquadLayout()
	for layout.Len() < size {
		if !layout.Add(*template) {
			t.Fatalf("could not place %d units in one squad", size)
		}
	}
	layout.SetLeader(0, 10)
	squadID := squadcore.CreateSquad(manager, squadcore.SquadSpec{Name: name, Units: layout.Units()})
	if squadID == 0 {
		t.Fatalf("CreateSquad(%s) failed", name)
	}
	return squadID
}

func newThreat(t *testing.T, manager *common.EntityManager, intensity int) (*ecs.Entity, *core.OverworldNodeData) {
	t.Helper()
	nodeID := threat.CreateThreatNode(manager, coords.LogicalPosition{X: 10, Y: 10}, "necromancer", intensity, 0)
	if nodeID == 0 {
		t.Fatal("CreateThreatNode failed")
	}
	entity := manager.FindEntityByID(nodeID)
	return entity, common.GetComponentType[*core.OverworldNodeData](entity, core.OverworldNodeComponent)
}

func influenceRadius(entity *ecs.Entity) int {
	return common.GetComponentType[*core.InfluenceData](entity, core.InfluenceComponent).Radius
}

// Winning weakens the threat by the enemies killed, even though the dead are
// disposed before the resolver runs, and the influence radius shrinks with it
// (bugs L7 and W6).
func TestOverworldVictory_WeakensTheThreatByCasualties(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	threatEntity, nodeData := newThreat(t, manager, 4)
	radiusBefore := influenceRadius(threatEntity)

	// Ten enemy units: two intensity points at five units per point
	enemies := []ecs.EntityID{
		newSquadOfSize(t, manager, "Enemy 1", 5),
		newSquadOfSize(t, manager, "Enemy 2", 5),
	}
	starter := &OverworldCombatResolver{
		ThreatNodeID:      threatEntity.GetID(),
		EnemySquadIDs:     enemies,
		EnemyUnitsAtStart: countLivingUnits(manager, enemies),
	}
	if starter.EnemyUnitsAtStart != 10 {
		t.Fatalf("enemy units at start = %d, want 10", starter.EnemyUnitsAtStart)
	}

	// Combat disposes destroyed squads and their units before the exit pipeline runs
	for _, squadID := range enemies {
		squadcore.DisposeSquadAndUnits(squadID, manager)
	}

	result := starter.Resolve(manager, combatlifecycle.ResolutionContext{
		Outcome: &combatlifecycle.EncounterOutcome{IsPlayerVictory: true},
	})
	if result == nil {
		t.Fatal("no resolution result")
	}

	if nodeData.Intensity != 2 {
		t.Errorf("intensity after victory = %d, want 2 (4 minus 10 kills / %d)", nodeData.Intensity, EnemiesPerIntensityPoint)
	}
	if got := influenceRadius(threatEntity); got != radiusBefore-2 {
		t.Errorf("influence radius after victory = %d, want %d", got, radiusBefore-2)
	}
}

// Killing enough enemies destroys the threat.
func TestOverworldVictory_DestroysAThreatReducedToZero(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	threatEntity, _ := newThreat(t, manager, 1)
	threatID := threatEntity.GetID()

	enemies := []ecs.EntityID{newSquadOfSize(t, manager, "Enemy", 5)}
	resolver := &OverworldCombatResolver{
		ThreatNodeID:      threatID,
		EnemySquadIDs:     enemies,
		EnemyUnitsAtStart: countLivingUnits(manager, enemies),
	}
	squadcore.DisposeSquadAndUnits(enemies[0], manager)

	resolver.Resolve(manager, combatlifecycle.ResolutionContext{
		Outcome: &combatlifecycle.EncounterOutcome{IsPlayerVictory: true},
	})

	if manager.FindEntityByID(threatID) != nil {
		t.Error("threat node still exists after a victory that reduced it to zero")
	}
	if threat.CountThreatNodes(manager) != 0 {
		t.Errorf("threat count = %d, want 0", threat.CountThreatNodes(manager))
	}
}

// Losing grows the threat and its radius, up to the maximum intensity.
func TestOverworldDefeat_GrowsTheThreatAndItsRadius(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	threatEntity, nodeData := newThreat(t, manager, 2)
	radiusBefore := influenceRadius(threatEntity)

	resolver := &OverworldCombatResolver{ThreatNodeID: threatEntity.GetID()}
	defeat := combatlifecycle.ResolutionContext{Outcome: &combatlifecycle.EncounterOutcome{IsPlayerVictory: false}}
	resolver.Resolve(manager, defeat)

	if nodeData.Intensity != 2+DefeatIntensityGrowth {
		t.Errorf("intensity after defeat = %d, want %d", nodeData.Intensity, 2+DefeatIntensityGrowth)
	}
	if got := influenceRadius(threatEntity); got != radiusBefore+DefeatIntensityGrowth {
		t.Errorf("influence radius after defeat = %d, want %d", got, radiusBefore+DefeatIntensityGrowth)
	}

	for i := 0; i < 20; i++ {
		resolver.Resolve(manager, defeat)
	}
	if nodeData.Intensity != core.GetMaxThreatIntensity() {
		t.Errorf("intensity after many defeats = %d, want the maximum %d", nodeData.Intensity, core.GetMaxThreatIntensity())
	}
}

// A threat node's NPC garrison is the enemy once. Combat disposes it, and the
// next fight at that node must still be able to start (bug L8).
func TestGarrisonedThreat_CanBeFoughtTwice(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	threatEntity, _ := newThreat(t, manager, 3)
	nodeID := threatEntity.GetID()

	if err := garrison.CreateNPCGarrison(manager, threatEntity, core.FactionNecromancers, 10); err != nil {
		t.Fatalf("CreateNPCGarrison: %v", err)
	}
	garrisonSquads := garrison.SquadsAtNode(manager, nodeID)
	if len(garrisonSquads) != 1 {
		t.Fatalf("garrison squads = %v, want one", garrisonSquads)
	}

	owner := manager.World.NewEntity()
	roster := rstr.NewSquadRoster(5)
	owner.AddComponent(rstr.SquadRosterComponent, roster)
	playerSquad := newSquadOfSize(t, manager, "Player", 3)
	if err := roster.AddSquad(playerSquad); err != nil {
		t.Fatal(err)
	}

	encounterData := &core.OverworldEncounterData{Level: 3, ThreatNodeID: nodeID}
	fight := func() []ecs.EntityID {
		t.Helper()
		encounterID := createEncounterEntity(manager, encounterData)
		spawned, err := SpawnCombatEntities(manager, owner.GetID(), coords.LogicalPosition{X: 20, Y: 20}, encounterData, encounterID)
		if err != nil {
			t.Fatalf("SpawnCombatEntities: %v", err)
		}
		return spawned.EnemySquadIDs
	}

	first := fight()
	if len(first) != 1 || first[0] != garrisonSquads[0] {
		t.Fatalf("first fight's enemies = %v, want the garrison %v", first, garrisonSquads)
	}

	// Combat teardown disposes the enemy squads, whatever the outcome
	for _, squadID := range first {
		squadcore.DisposeSquadAndUnits(squadID, manager)
	}
	if garrison.IsNodeGarrisoned(manager, nodeID) {
		t.Fatal("node still reports a garrison after its squads were disposed")
	}

	second := fight()
	if len(second) == 0 {
		t.Fatal("second fight has no enemies")
	}
	for _, squadID := range second {
		if manager.FindEntityByID(squadID) == nil {
			t.Errorf("second fight lists enemy squad %d, which does not exist", squadID)
		}
	}
}

// Auto-deploy leaves garrisoned squads at their node (bug L14).
func TestAutoDeploy_SkipsGarrisonedSquads(t *testing.T) {
	manager := testfx.NewTestEntityManager()

	owner := manager.World.NewEntity()
	roster := rstr.NewSquadRoster(5)
	owner.AddComponent(rstr.SquadRosterComponent, roster)

	free := newSquadOfSize(t, manager, "Free", 3)
	stationed := newSquadOfSize(t, manager, "Stationed", 3)
	for _, squadID := range []ecs.EntityID{free, stationed} {
		if err := roster.AddSquad(squadID); err != nil {
			t.Fatal(err)
		}
	}
	stationedData := common.GetComponentTypeByID[*squadcore.SquadData](manager, stationed, squadcore.SquadComponent)
	stationedData.GarrisonedAtNodeID = 999

	deployed, err := ensurePlayerSquadsDeployed(owner.GetID(), manager)
	if err != nil {
		t.Fatalf("ensurePlayerSquadsDeployed: %v", err)
	}
	if len(deployed) != 1 || deployed[0] != free {
		t.Errorf("deployed = %v, want only the free squad %d", deployed, free)
	}
	if stationedData.IsDeployed {
		t.Error("the garrisoned squad was marked deployed")
	}
}
