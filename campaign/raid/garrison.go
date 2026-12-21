package raid

import (
	"fmt"

	"game_main/core/common"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"
	"game_main/world/garrisongen"

	"github.com/bytearena/ecs"
)

// GenerateGarrison creates a complete garrison defense as ECS entities across multiple floors.
// It builds the DAG for each floor, assigns archetypes to rooms, and instantiates garrison squads.
// Returns the raid state entity ID.
func GenerateGarrison(manager *common.EntityManager, floorCount int, commanderID ecs.EntityID, playerEntityID ecs.EntityID, playerSquadIDs []ecs.EntityID) ecs.EntityID {
	// Create raid state entity
	raidEntity := manager.World.NewEntity()
	raidEntityID := raidEntity.GetID()

	raidState := &RaidStateData{
		CurrentFloor:   1,
		TotalFloors:    floorCount,
		Status:         RaidActive,
		CommanderID:    commanderID,
		PlayerEntityID: playerEntityID,
		PlayerSquadIDs: append([]ecs.EntityID{}, playerSquadIDs...),
	}
	raidEntity.AddComponent(RaidStateComponent, raidState)

	// Generate each floor
	for floor := 1; floor <= floorCount; floor++ {
		generateFloor(manager, floor)
	}

	return raidEntityID
}

// DisposeRaidEntities removes every entity GenerateGarrison created: garrison and
// reserve squads (along with their units), plus the room, alert, floor state,
// deployment, and raid state entities. It is the inverse of GenerateGarrison.
//
// Player squads are deliberately left alone — they belong to the commander's
// roster and outlive the raid.
//
// Entities are located by tag rather than through the ID lists on RoomData and
// FloorStateData: combat teardown disposes the garrison squads of any room that
// was actually fought (ExecuteCombatExit runs TeardownCombat before the
// post-combat callback reaches finishRaid), so by the time a raid ends those
// lists name entities that are already gone.
func DisposeRaidEntities(manager *common.EntityManager) {
	// Collect the squad IDs before disposing any of them: DisposeSquadAndUnits
	// reads the squad-member view that disposal also mutates.
	var garrisonSquadIDs []ecs.EntityID
	for _, result := range manager.World.Query(GarrisonSquadTag) {
		garrisonSquadIDs = append(garrisonSquadIDs, result.Entity.GetID())
	}
	for _, squadID := range garrisonSquadIDs {
		squadcore.DisposeSquadAndUnits(squadID, manager)
	}

	manager.DisposeEntitiesByTag(RoomDataTag)
	manager.DisposeEntitiesByTag(AlertDataTag)
	manager.DisposeEntitiesByTag(FloorStateTag)
	manager.DisposeEntitiesByTag(DeploymentTag)
	manager.DisposeEntitiesByTag(RaidStateTag)
}

// generateFloor builds one garrison floor: DAG, rooms, alert, and garrison squads.
func generateFloor(manager *common.EntityManager, floorNumber int) {
	// Build abstract DAG from worldmap package
	dag := garrisongen.BuildGarrisonDAG(floorNumber)

	// Create alert data entity for this floor
	alertEntity := manager.World.NewEntity()
	alertEntity.AddComponent(AlertDataComponent, &AlertData{
		FloorNumber:    floorNumber,
		CurrentLevel:   0,
		EncounterCount: 0,
	})

	// Create room data entities from DAG
	buildFloorGraph(manager, dag, floorNumber)

	// Assign archetypes to rooms
	assignments := AssignArchetypesToFloor(dag, floorNumber)

	// Instantiate garrison squads and link to rooms
	var reserveSquadIDs []ecs.EntityID

	// Rooms are garrisoned in the DAG's node order, not the map's: building a
	// squad rolls on the game stream, so the order decides what each room gets.
	for _, node := range dag.Nodes {
		nodeID := node.ID
		archetypeName, assigned := assignments[nodeID]
		if !assigned {
			continue
		}
		squadID := InstantiateGarrisonSquad(manager, GetArchetype(archetypeName), floorNumber, nodeID, false)
		if squadID != 0 {
			// Link squad to room
			roomData := GetRoomData(manager, nodeID, floorNumber)
			if roomData != nil {
				roomData.GarrisonSquadIDs = append(roomData.GarrisonSquadIDs, squadID)
			}
		}
	}

	// Create reserve squads per floor (not assigned to rooms)
	reserveArchetypes := ReserveArchetypes()

	reserveCount := ReserveCountForFloor(floorNumber)
	for i := 0; i < reserveCount; i++ {
		archName := reserveArchetypes[common.RandomInt(len(reserveArchetypes))]
		archetype := GetArchetype(archName)
		if archetype != nil {
			squadID := InstantiateGarrisonSquad(manager, archetype, floorNumber, -1, true)
			if squadID != 0 {
				reserveSquadIDs = append(reserveSquadIDs, squadID)
			}
		}
	}

	// Create floor state entity
	floorEntity := manager.World.NewEntity()
	floorEntity.AddComponent(FloorStateComponent, &FloorStateData{
		FloorNumber:     floorNumber,
		ReserveSquadIDs: reserveSquadIDs,
	})

}

// InstantiateGarrisonSquad creates a garrison squad from an archetype definition.
// Built with squadcore.CreateSquad at the origin (garrison squads are placed when combat starts).
// Returns the squad entity ID, or 0 if the archetype is nil or has no valid units.
func InstantiateGarrisonSquad(manager *common.EntityManager, archetype *SquadArchetype, floorNumber, roomNodeID int, isReserve bool) ecs.EntityID {
	if archetype == nil {
		return 0
	}

	// Build placements from the archetype: its JSON says where each unit stands
	var units []squadcore.UnitPlacement
	for _, au := range archetype.Units {
		template := unitdefs.GetTemplateByUnitType(au.MonsterType)
		if template == nil {
			fmt.Printf("WARNING: Monster template '%s' not found for archetype '%s'\n", au.MonsterType, archetype.Name)
			continue
		}

		// Copy the template; the archetype may override the footprint
		ut := *template
		if au.GridWidth > 0 {
			ut.GridWidth = au.GridWidth
		}
		if au.GridHeight > 0 {
			ut.GridHeight = au.GridHeight
		}
		units = append(units, squadcore.UnitPlacement{
			Template: ut,
			Row:      au.GridRow,
			Col:      au.GridCol,
			IsLeader: au.IsLeader,
		})
	}

	if len(units) == 0 {
		fmt.Printf("WARNING: No valid units for archetype '%s'\n", archetype.Name)
		return 0
	}

	// Garrison squads get their map position when combat starts
	squadID := squadcore.CreateSquad(manager, squadcore.SquadSpec{
		Name:  fmt.Sprintf("%s (F%d)", archetype.DisplayName, floorNumber),
		Units: units,
	})

	// Add garrison squad component
	squadEntity := manager.FindEntityByID(squadID)
	if squadEntity != nil {
		squadEntity.AddComponent(GarrisonSquadComponent, &GarrisonSquadData{
			ArchetypeName: archetype.Name,
			FloorNumber:   floorNumber,
			RoomNodeID:    roomNodeID,
			IsReserve:     isReserve,
		})
	}

	return squadID
}
