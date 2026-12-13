package squadcore

import (
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/squads/unitdefs"

	"github.com/bytearena/ecs"
)

// ========================================
// LEADER COMPONENT HELPERS
// ========================================

// AddLeaderComponents adds the LeaderComponent to a unit entity.
func AddLeaderComponents(entity *ecs.Entity) {
	entity.AddComponent(LeaderComponent, &LeaderData{})
}

// RemoveLeaderComponents removes the LeaderComponent from a unit entity.
func RemoveLeaderComponents(entity *ecs.Entity) {
	if entity.HasComponent(LeaderComponent) {
		entity.RemoveComponent(LeaderComponent)
	}
}

// ========================================
// GRID VALIDATION HELPERS
// ========================================

// ValidateGridPlacement validates that a unit of the given size fits within the
// squad grid at the specified anchor position. width/height of 0 are treated as 1.
// Used by all squad creation and placement paths.
func ValidateGridPlacement(row, col, width, height int) error {
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	if row < 0 || col < 0 {
		return fmt.Errorf("invalid anchor position (%d, %d)", row, col)
	}
	if width > SquadGridSize {
		return fmt.Errorf("invalid grid width %d: must be 1-%d", width, SquadGridSize)
	}
	if height > SquadGridSize {
		return fmt.Errorf("invalid grid height %d: must be 1-%d", height, SquadGridSize)
	}
	if row+height > SquadGridSize || col+width > SquadGridSize {
		return fmt.Errorf("unit would extend outside grid at position (%d, %d) with size %dx%d",
			row, col, width, height)
	}
	return nil
}

// ValidateGridAnchor validates that an anchor cell (row, col) is within the squad grid.
// Equivalent to ValidateGridPlacement with width=1, height=1.
func ValidateGridAnchor(row, col int) error {
	return ValidateGridPlacement(row, col, 1, 1)
}

// validateFootprintFree checks that a unit of the given size, anchored at
// (row, col), lies inside the squad grid and that none of its cells is occupied
// by another unit of the squad. ignoreUnitID is the unit being placed or moved
// (0 if it is not in the squad yet). Every path that puts a unit on a squad grid
// uses this, so a multi-cell unit cannot overlap another or hang off the grid.
func validateFootprintFree(squadID ecs.EntityID, row, col, width, height int, ignoreUnitID ecs.EntityID, manager *common.EntityManager) error {
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	if err := ValidateGridPlacement(row, col, width, height); err != nil {
		return err
	}
	for r := row; r < row+height; r++ {
		for c := col; c < col+width; c++ {
			for _, existingID := range GetUnitIDsAtGridPosition(squadID, r, c, manager) {
				if existingID != ignoreUnitID {
					return fmt.Errorf("cell (%d, %d) already occupied by another unit", r, c)
				}
			}
		}
	}
	return nil
}

// hideUnitRenderable marks a unit's renderable as invisible. Units inside a squad
// never render themselves on the world map; only the squad entity does.
// No-op if the unit has no RenderableComponent.
func hideUnitRenderable(unitEntity *ecs.Entity) {
	r := common.GetComponentType[*common.Renderable](unitEntity, common.RenderableComponent)
	if r != nil {
		r.Visible = false
	}
}

// attachUnitToSquadAtGrid is the shared tail of all unit-placement paths:
// link the unit to its squad, write its grid anchor, hide its renderable, and
// promote it to leader (refreshing the squad's renderable) when the squad
// has none. Callers must validate capacity and occupancy first.
func attachUnitToSquadAtGrid(
	squadID ecs.EntityID,
	unitEntity *ecs.Entity,
	gridRow, gridCol int,
	manager *common.EntityManager,
) {
	unitEntity.AddComponent(SquadMemberComponent, &SquadMemberData{
		SquadID: squadID,
	})

	if gridPos := common.GetComponentType[*GridPositionData](unitEntity, GridPositionComponent); gridPos != nil {
		gridPos.AnchorRow = gridRow
		gridPos.AnchorCol = gridCol
	}

	hideUnitRenderable(unitEntity)

	if GetLeaderID(squadID, manager) == 0 {
		AddLeaderComponents(unitEntity)
		if squadEntity := GetSquadEntity(squadID, manager); squadEntity != nil {
			SetSquadRenderableFromLeader(squadID, squadEntity, manager)
		}
	}
}

// ========================================
// SQUAD RELATED
// ========================================

// CreateEmptySquad creates a new empty squad and returns its ID
func CreateEmptySquad(squadmanager *common.EntityManager,
	squadName string) ecs.EntityID {

	squadEntity := squadmanager.World.NewEntity()
	squadID := squadEntity.GetID()

	squadEntity.AddComponent(SquadComponent, &SquadData{
		SquadID:    squadID,
		Name:       squadName,
		IsDeployed: false, // New squads start in reserves (not on map)
	})

	squadEntity.AddComponent(common.PositionComponent, &coords.LogicalPosition{})

	return squadID
}

// gridRow and gridCol are the row and col we want to anchor the unit at
func AddUnitToSquad(
	squadID ecs.EntityID,
	squadmanager *common.EntityManager,
	unit unitdefs.UnitTemplate,
	gridRow, gridCol int) (ecs.EntityID, error) {

	// The unit's whole footprint must be inside the grid and free
	width, height := unit.Footprint()
	if err := validateFootprintFree(squadID, gridRow, gridCol, width, height, 0, squadmanager); err != nil {
		return 0, err
	}

	// Check capacity before adding unit
	unitCapacityCost := unit.Attributes.GetCapacityCost()
	if !CanAddUnitToSquad(squadID, unitCapacityCost, squadmanager) {
		remaining := GetSquadRemainingCapacity(squadID, squadmanager)
		return 0, fmt.Errorf("insufficient squad capacity: need %.2f, have %.2f remaining (unit %s costs %.2f)",
			unitCapacityCost, remaining, unit.UnitType, unitCapacityCost)
	}

	// Create unit entity (adds GridPositionComponent with default 0,0)
	unitEntity, err := CreateUnitEntity(squadmanager, unit)
	if err != nil {
		return 0, fmt.Errorf("invalid unit for %s: %w", unit.UnitType, err)
	}

	attachUnitToSquadAtGrid(squadID, unitEntity, gridRow, gridCol, squadmanager)

	return unitEntity.GetID(), nil
}

// PlaceUnitInSquad places an existing entity into a squad at the specified grid position.
// Unlike AddUnitToSquad, this does NOT create a new entity — it reuses the given entity.
// The entity must already have GridPositionComponent and AttributeComponent.
func PlaceUnitInSquad(squadID ecs.EntityID, unitEntityID ecs.EntityID, manager *common.EntityManager, gridRow, gridCol int) error {
	// The unit's whole footprint must be inside the grid and free. (An entity
	// without a grid component is rejected below; treat it as 1x1 here.)
	width, height := 1, 1
	if gridPos := common.GetComponentTypeByID[*GridPositionData](manager, unitEntityID, GridPositionComponent); gridPos != nil {
		width, height = gridPos.CellWidth, gridPos.CellHeight
	}
	if err := validateFootprintFree(squadID, gridRow, gridCol, width, height, unitEntityID, manager); err != nil {
		return err
	}

	// Check capacity
	attr := common.GetComponentTypeByID[*common.Attributes](manager, unitEntityID, common.AttributeComponent)
	if attr == nil {
		return fmt.Errorf("unit entity has no attributes")
	}
	unitCapacityCost := attr.GetCapacityCost()
	if !CanAddUnitToSquad(squadID, unitCapacityCost, manager) {
		remaining := GetSquadRemainingCapacity(squadID, manager)
		return fmt.Errorf("insufficient squad capacity: need %.2f, have %.2f remaining",
			unitCapacityCost, remaining)
	}

	unitEntity := manager.FindEntityByID(unitEntityID)
	if unitEntity == nil {
		return fmt.Errorf("unit entity %d not found", unitEntityID)
	}

	// Caller contract: entity must already have GridPositionComponent.
	if !unitEntity.HasComponent(GridPositionComponent) {
		return fmt.Errorf("unit entity has no GridPositionComponent")
	}

	attachUnitToSquadAtGrid(squadID, unitEntity, gridRow, gridCol, manager)
	return nil
}

// UnassignUnitFromSquad removes a unit from its squad WITHOUT disposing the entity.
// The entity stays alive in the ECS world (remains in roster pool).
func UnassignUnitFromSquad(unitEntityID ecs.EntityID, manager *common.EntityManager) error {
	if !manager.HasComponent(unitEntityID, SquadMemberComponent) {
		return fmt.Errorf("unit is not in a squad")
	}

	unitEntity := manager.FindEntityByID(unitEntityID)
	if unitEntity == nil {
		return fmt.Errorf("unit entity %d not found", unitEntityID)
	}

	// If this unit is the leader, strip leader components to prevent orphaning
	if unitEntity.HasComponent(LeaderComponent) {
		RemoveLeaderComponents(unitEntity)
	}

	// Remove squad membership
	unitEntity.RemoveComponent(SquadMemberComponent)

	// Reset grid position anchor to 0,0
	gridPos := common.GetComponentType[*GridPositionData](unitEntity, GridPositionComponent)
	if gridPos != nil {
		gridPos.AnchorRow = 0
		gridPos.AnchorCol = 0
	}

	return nil
}

func MoveUnitInSquad(unitEntityID ecs.EntityID, newRow, newCol int, ecsmanager *common.EntityManager) error {
	if !ecsmanager.HasComponent(unitEntityID, SquadMemberComponent) {
		return fmt.Errorf("unit is not in a squad")
	}

	gridPosData := common.GetComponentTypeByID[*GridPositionData](ecsmanager, unitEntityID, GridPositionComponent)
	if gridPosData == nil {
		return fmt.Errorf("unit entity not found")
	}

	memberData := common.GetComponentTypeByID[*SquadMemberData](ecsmanager, unitEntityID, SquadMemberComponent)

	// The whole footprint must fit and be free (ignoring the unit itself)
	if err := validateFootprintFree(memberData.SquadID, newRow, newCol,
		gridPosData.CellWidth, gridPosData.CellHeight, unitEntityID, ecsmanager); err != nil {
		return err
	}

	// Update grid position (anchor only, width/height remain the same)
	gridPosData.AnchorRow = newRow
	gridPosData.AnchorCol = newCol

	return nil
}

// UnitPlacement is one unit of a squad to build: which kind of unit, where its
// anchor cell is on the squad grid, and whether it leads the squad.
type UnitPlacement struct {
	Template unitdefs.UnitTemplate
	Row, Col int
	IsLeader bool
}

// SquadSpec describes a squad to build.
type SquadSpec struct {
	Name     string
	Position coords.LogicalPosition
	Units    []UnitPlacement

	// NoSprites builds the squad without loading unit images. The units are
	// otherwise identical; headless callers (the combat simulator, tests) set it.
	NoSprites bool
}

// CreateSquad builds a squad and its units from a spec. It is the one way a squad
// is created with units already in it. Units are built by buildUnit, so each gets
// exactly the template it was given, attributes included.
//
// A unit whose footprint leaves the grid or overlaps an earlier unit is skipped
// with a warning; use SquadLayout to produce placements that always fit.
func CreateSquad(manager *common.EntityManager, spec SquadSpec) ecs.EntityID {
	squadEntity := manager.World.NewEntity()
	squadID := squadEntity.GetID()

	squadEntity.AddComponent(SquadComponent, &SquadData{
		SquadID:    squadID,
		Name:       spec.Name,
		IsDeployed: false,
	})
	position := spec.Position
	squadEntity.AddComponent(common.PositionComponent, &position)

	var occupied [SquadGridSize][SquadGridSize]bool
	for _, placement := range spec.Units {
		placeSquadUnit(manager, squadID, spec, placement, &occupied)
	}

	// Set squad's renderable to the leader's sprite so it appears on the world map.
	SetSquadRenderableFromLeader(squadID, squadEntity, manager)

	return squadID
}

// placeSquadUnit validates, builds and attaches one unit of a squad under
// construction, marking its cells in occupied. Logs a warning and changes
// nothing if the unit cannot be placed.
func placeSquadUnit(
	manager *common.EntityManager,
	squadID ecs.EntityID,
	spec SquadSpec,
	placement UnitPlacement,
	occupied *[SquadGridSize][SquadGridSize]bool,
) {
	width, height := placement.Template.Footprint()

	if err := ValidateGridPlacement(placement.Row, placement.Col, width, height); err != nil {
		fmt.Printf("Warning: %v, skipping\n", err)
		return
	}

	for r := placement.Row; r < placement.Row+height; r++ {
		for c := placement.Col; c < placement.Col+width; c++ {
			if occupied[r][c] {
				fmt.Printf("Warning: Cell (%d,%d) already occupied, cannot place %dx%d unit at (%d,%d)\n",
					r, c, width, height, placement.Row, placement.Col)
				return
			}
		}
	}

	unitEntity, err := buildUnit(manager, placement.Template, spec.Position, !spec.NoSprites)
	if err != nil {
		fmt.Printf("Warning: %v, skipping\n", err)
		return
	}
	hideUnitRenderable(unitEntity)

	unitEntity.AddComponent(SquadMemberComponent, &SquadMemberData{SquadID: squadID})
	if gridPos := common.GetComponentType[*GridPositionData](unitEntity, GridPositionComponent); gridPos != nil {
		gridPos.AnchorRow = placement.Row
		gridPos.AnchorCol = placement.Col
	}
	if placement.IsLeader {
		AddLeaderComponents(unitEntity)
	}

	for r := placement.Row; r < placement.Row+height; r++ {
		for c := placement.Col; c < placement.Col+width; c++ {
			occupied[r][c] = true
		}
	}
}

// SetSquadRenderableFromLeader copies the leader unit's sprite to the squad entity.
// This makes the squad render on the world map using the leader's image.
// If no leader is found, the squad will have no renderable (won't display on map).
func SetSquadRenderableFromLeader(squadID ecs.EntityID, squadEntity *ecs.Entity, ecsmanager *common.EntityManager) {
	// Find the leader unit
	leaderID := GetLeaderID(squadID, ecsmanager)
	if leaderID == 0 {
		return
	}

	// Get the leader entity
	leaderEntity := ecsmanager.FindEntityByID(leaderID)
	if leaderEntity == nil {
		return
	}

	// Get the leader's renderable
	leaderRenderable := common.GetComponentType[*common.Renderable](leaderEntity, common.RenderableComponent)
	if leaderRenderable == nil || leaderRenderable.Image == nil {
		return
	}

	// Add/update the squad's renderable with the leader's image
	squadEntity.AddComponent(common.RenderableComponent, &common.Renderable{
		Image:   leaderRenderable.Image,
		Visible: true,
	})
}

// ========================================
// ENTITY DISPOSAL FUNCTIONS
// ========================================

// DisposeDeadUnitsInSquad disposes all dead units (CurrentHealth <= 0) in a squad.
// Returns the number of units disposed.
// Use this to clean up dead units after combat while the squad survives.
func DisposeDeadUnitsInSquad(squadID ecs.EntityID, manager *common.EntityManager) int {
	unitIDs := GetUnitIDsInSquad(squadID, manager)
	disposedCount := 0

	for _, unitID := range unitIDs {
		entity := manager.FindEntityByID(unitID)
		if entity == nil {
			continue
		}

		attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent)
		if attr != nil && attr.CurrentHealth <= 0 {
			// Unit is dead, dispose it
			pos := common.GetComponentType[*coords.LogicalPosition](entity, common.PositionComponent)
			manager.CleanDisposeEntity(entity, pos)
			disposedCount++
		}
	}

	return disposedCount
}

// DisposeSquadAndUnits disposes a squad entity and ALL its units (dead or alive).
// Use this when a squad is destroyed and needs complete cleanup.
// This removes all entities from the ECS world.
func DisposeSquadAndUnits(squadID ecs.EntityID, manager *common.EntityManager) {
	// Get the squad entity first (use direct ID lookup for reliability)
	squadEntity := manager.FindEntityByID(squadID)

	// Get all units before disposing (query won't work after squad is gone)
	unitIDs := GetUnitIDsInSquad(squadID, manager)

	// Dispose all units first
	for _, unitID := range unitIDs {
		entity := manager.FindEntityByID(unitID)
		if entity == nil {
			continue
		}

		pos := common.GetComponentType[*coords.LogicalPosition](entity, common.PositionComponent)
		manager.CleanDisposeEntity(entity, pos)
	}

	// Now dispose the squad entity itself
	if squadEntity != nil {
		pos := common.GetComponentType[*coords.LogicalPosition](squadEntity, common.PositionComponent)
		manager.CleanDisposeEntity(squadEntity, pos)
	}
}

// ResetSquadDeployment unregisters the squad and its units from the spatial
// position system and clears the IsDeployed flag. Used when a squad leaves the
// tactical map (combat exit, garrison-defenders returning to their node) but
// the squad entities themselves must survive in ECS for future deployment.
//
// Counterpart to MarkSquadsDeployed in mind/combatlifecycle/enrollment.go.
func ResetSquadDeployment(manager *common.EntityManager, squadEntity *ecs.Entity) {
	if squadEntity == nil {
		return
	}

	manager.UnregisterEntityPosition(squadEntity)

	for _, unitID := range GetUnitIDsInSquad(squadEntity.GetID(), manager) {
		unitEntity := manager.FindEntityByID(unitID)
		if unitEntity == nil {
			continue
		}
		manager.UnregisterEntityPosition(unitEntity)
	}

	squadData := common.GetComponentType[*SquadData](squadEntity, SquadComponent)
	if squadData != nil {
		squadData.IsDeployed = false
	}
}
