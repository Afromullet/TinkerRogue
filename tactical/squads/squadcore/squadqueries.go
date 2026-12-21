package squadcore

import (
	"game_main/core/common"
	"game_main/core/config"
	"game_main/core/coords"
	"game_main/tactical/squads/unitdefs"
	"math"

	"github.com/bytearena/ecs"
)

// CanUnitAttack reports whether a unit is alive, can act, and is within attack range
// of a target at the given squad distance. Lives in squadcore because every component
// it inspects lives on the unit's Attributes — no combat-math concern.
func CanUnitAttack(attackerID ecs.EntityID, squadDistance int, manager *common.EntityManager) bool {
	entity := manager.FindEntityByID(attackerID)
	if entity == nil {
		return false
	}

	attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent)
	if attr == nil || attr.CurrentHealth <= 0 || !attr.CanAct {
		return false
	}

	return attr.AttackRange >= squadDistance
}

// ForEachUnitWithAttrs invokes fn for every unit across the given squads that has an
// Attributes component. Missing entities and units without Attributes are skipped.
// Return false from fn to stop iteration early; returns true if iteration completed,
// false if fn signaled early termination.
func ForEachUnitWithAttrs(
	manager *common.EntityManager,
	squadIDs []ecs.EntityID,
	fn func(unitID ecs.EntityID, attr *common.Attributes) bool,
) bool {
	for _, squadID := range squadIDs {
		for _, unitID := range GetUnitIDsInSquad(squadID, manager) {
			attr := getUnitAttributes(unitID, manager)
			if attr == nil {
				continue
			}
			if !fn(unitID, attr) {
				return false
			}
		}
	}
	return true
}

// CountLivingUnitsInSquad returns the number of units in a squad with CurrentHealth > 0.
func CountLivingUnitsInSquad(manager *common.EntityManager, squadID ecs.EntityID) int {
	count := 0
	ForEachUnitWithAttrs(manager, []ecs.EntityID{squadID}, func(_ ecs.EntityID, attr *common.Attributes) bool {
		if attr.CurrentHealth > 0 {
			count++
		}
		return true
	})
	return count
}

// GetUnitIDsAtGridPosition returns unit IDs occupying a specific grid cell
func GetUnitIDsAtGridPosition(squadID ecs.EntityID, row, col int, squadmanager *common.EntityManager) []ecs.EntityID {
	var unitIDs []ecs.EntityID

	for _, result := range squadMemberView.Get() {
		unitEntity := result.Entity

		memberData := common.GetComponentType[*SquadMemberData](unitEntity, SquadMemberComponent)
		if memberData.SquadID != squadID {
			continue
		}

		if !unitEntity.HasComponent(GridPositionComponent) {
			continue
		}

		gridPos := common.GetComponentType[*GridPositionData](unitEntity, GridPositionComponent)

		// Check if this unit occupies the queried cell (supports multi-cell units)
		if gridPos.OccupiesCell(row, col) {
			unitIDs = append(unitIDs, unitEntity.GetID())
		}
	}

	return unitIDs
}

// GetUnitIDsInSquad returns unit IDs belonging to a squad
// Uses package-level ecs.View for zero-allocation reads instead of World.Query.
// Returns ecs.EntityID (native type), not entity pointers
func GetUnitIDsInSquad(squadID ecs.EntityID, squadmanager *common.EntityManager) []ecs.EntityID {
	var unitIDs []ecs.EntityID

	for _, result := range squadMemberView.Get() {
		unitEntity := result.Entity
		memberData := common.GetComponentType[*SquadMemberData](unitEntity, SquadMemberComponent)

		if memberData.SquadID == squadID {
			unitID := unitEntity.GetID()
			unitIDs = append(unitIDs, unitID)
		}
	}

	return unitIDs
}

// GetSquadEntity finds squad entity by squad ID using the package-level squad view.
// Returns the entity pointer, or nil if no squad has the given ID.
func GetSquadEntity(squadID ecs.EntityID, squadmanager *common.EntityManager) *ecs.Entity {
	for _, result := range squadView.Get() {
		squadEntity := result.Entity
		squadData := common.GetComponentType[*SquadData](squadEntity, SquadComponent)
		if squadData != nil && squadData.SquadID == squadID {
			return squadEntity
		}
	}
	return nil
}

// GetLeaderID finds the leader unit ID of a squad using the package-level leader view.
// Returns 0 if the squad has no leader.
func GetLeaderID(squadID ecs.EntityID, squadmanager *common.EntityManager) ecs.EntityID {
	for _, result := range leaderView.Get() {
		leaderEntity := result.Entity
		memberData := common.GetComponentType[*SquadMemberData](leaderEntity, SquadMemberComponent)
		if memberData != nil && memberData.SquadID == squadID {
			return leaderEntity.GetID()
		}
	}
	return 0
}

// FindAllSquads returns every squad ID currently in the world.
func FindAllSquads(squadmanager *common.EntityManager) []ecs.EntityID {
	allSquads := make([]ecs.EntityID, 0)
	for _, result := range squadView.Get() {
		squadData := common.GetComponentType[*SquadData](result.Entity, SquadComponent)
		if squadData != nil {
			allSquads = append(allSquads, squadData.SquadID)
		}
	}
	return allSquads
}

// GetUnitType returns the unit type string for a unit entity, or "" if not found.
func GetUnitType(unitID ecs.EntityID, manager *common.EntityManager) string {
	data := common.GetComponentTypeByID[*UnitTypeData](manager, unitID, UnitTypeComponent)
	if data == nil {
		return ""
	}
	return data.UnitType
}

// IsSquadDestroyed checks if all units are dead by iterating alive units.
// Returns true if squad not found, has no units, or all units are dead.
func IsSquadDestroyed(squadID ecs.EntityID, squadmanager *common.EntityManager) bool {
	if len(GetUnitIDsInSquad(squadID, squadmanager)) == 0 {
		return true
	}

	foundAlive := false
	ForEachUnitWithAttrs(squadmanager, []ecs.EntityID{squadID}, func(_ ecs.EntityID, attr *common.Attributes) bool {
		if attr.CurrentHealth > 0 {
			foundAlive = true
			return false
		}
		return true
	})
	return !foundAlive
}

// WouldSquadSurvive checks if a squad would have any survivors after predicted damage is applied
// Used during combat calculation to determine if counterattacks should happen
func WouldSquadSurvive(squadID ecs.EntityID, predictedDamage map[ecs.EntityID]int, manager *common.EntityManager) bool {
	unitIDs := GetUnitIDsInSquad(squadID, manager)

	for _, unitID := range unitIDs {
		entity := manager.FindEntityByID(unitID)
		if entity == nil {
			continue
		}

		attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent)
		if attr == nil {
			continue
		}

		// Check if unit would survive after predicted damage
		damageToThisUnit := predictedDamage[unitID]
		if attr.CurrentHealth-damageToThisUnit > 0 {
			return true // Found at least one unit that would survive
		}
	}

	return false // No survivors
}

// ========================================
// HELPER FUNCTIONS
// ========================================

// GetAliveUnitAttributes returns the attributes component for a unit if it's alive
// Returns nil if entity not found, no attributes, or unit is dead
func GetAliveUnitAttributes(unitID ecs.EntityID, manager *common.EntityManager) *common.Attributes {
	entity := manager.FindEntityByID(unitID)
	if entity == nil {
		return nil
	}

	attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent)
	if attr == nil || attr.CurrentHealth <= 0 {
		return nil
	}

	return attr
}

// getUnitAttributes returns the attributes component for a unit (dead or alive)
// Returns nil if entity not found or no attributes
func getUnitAttributes(unitID ecs.EntityID, manager *common.EntityManager) *common.Attributes {
	entity := manager.FindEntityByID(unitID)
	if entity == nil {
		return nil
	}

	return common.GetComponentType[*common.Attributes](entity, common.AttributeComponent)
}

// ========================================
// CAPACITY SYSTEM QUERIES
// ========================================

// GetSquadUsedCapacity calculates total capacity consumed by all units in squad
func GetSquadUsedCapacity(squadID ecs.EntityID, squadmanager *common.EntityManager) float64 {
	unitIDs := GetUnitIDsInSquad(squadID, squadmanager)
	totalUsed := 0.0

	for _, unitID := range unitIDs {
		attr := getUnitAttributes(unitID, squadmanager)
		if attr == nil {
			continue
		}

		totalUsed += attr.GetCapacityCost()
	}

	return totalUsed
}

// GetSquadTotalCapacity returns the squad's total capacity based on leader's Leadership
// Returns 0 if squad has no leader (or defaults to 6 if no leader found)
func GetSquadTotalCapacity(squadID ecs.EntityID, squadmanager *common.EntityManager) int {
	leaderID := GetLeaderID(squadID, squadmanager)
	if leaderID == 0 {
		// No leader found - return default minimum capacity
		return config.Combat.BaseCapacity
	}

	attr := getUnitAttributes(leaderID, squadmanager)
	if attr == nil {
		return config.Combat.BaseCapacity
	}

	return attr.GetUnitCapacity()
}

// GetSquadRemainingCapacity returns how much capacity is available
func GetSquadRemainingCapacity(squadID ecs.EntityID, squadmanager *common.EntityManager) float64 {
	total := float64(GetSquadTotalCapacity(squadID, squadmanager))
	used := GetSquadUsedCapacity(squadID, squadmanager)
	return total - used
}

// CanAddUnitToSquad checks if a unit can be added without exceeding capacity
// Returns true if there's enough remaining capacity, false otherwise
func CanAddUnitToSquad(squadID ecs.EntityID, unitCapacityCost float64, squadmanager *common.EntityManager) bool {
	remaining := GetSquadRemainingCapacity(squadID, squadmanager)
	return remaining >= unitCapacityCost
}

// IsSquadOverCapacity checks if squad currently exceeds its capacity limit
// Used for displaying warnings when leader changes or dies
func IsSquadOverCapacity(squadID ecs.EntityID, squadmanager *common.EntityManager) bool {
	return GetSquadRemainingCapacity(squadID, squadmanager) < 0
}

// ========================================
// RANGE AND DISTANCE QUERIES
// ========================================

// GetSquadDistance calculates the Chebyshev distance (max(|dx|, |dy|)) between two squads
// based on their world positions. This matches the tactical grid movement system where
// diagonal moves cost 1. Returns -1 if either squad is not found or missing a position component.
func GetSquadDistance(squad1ID, squad2ID ecs.EntityID, squadmanager *common.EntityManager) int {
	squad1Entity := GetSquadEntity(squad1ID, squadmanager)
	squad2Entity := GetSquadEntity(squad2ID, squadmanager)

	if squad1Entity == nil || squad2Entity == nil {
		return -1
	}

	// Check if both squads have position components
	if !squad1Entity.HasComponent(common.PositionComponent) || !squad2Entity.HasComponent(common.PositionComponent) {
		return -1
	}

	pos1 := common.GetComponentType[*coords.LogicalPosition](squad1Entity, common.PositionComponent)
	pos2 := common.GetComponentType[*coords.LogicalPosition](squad2Entity, common.PositionComponent)

	// Use Chebyshev distance consistently with combat system
	return pos1.ChebyshevDistance(pos2)
}

// squadMovementSpeed returns the lowest Attributes.MovementSpeed among the squad's
// living units, and whether the squad has any living unit at all.
func squadMovementSpeed(squadID ecs.EntityID, manager *common.EntityManager) (int, bool) {
	minSpeed := math.MaxInt32
	found := false

	for _, unitID := range GetUnitIDsInSquad(squadID, manager) {
		attr := GetAliveUnitAttributes(unitID, manager)
		if attr == nil {
			continue
		}
		found = true
		if attr.MovementSpeed < minSpeed {
			minSpeed = attr.MovementSpeed
		}
	}

	if !found {
		return 0, false
	}
	return minSpeed, true
}

// GetSquadMovementSpeed returns the squad's movement speed: the squad moves at the
// speed of its slowest living member. Reads Attributes.MovementSpeed, the single
// home for the stat, so active effects are included.
// Returns 0 if the squad has no living units.
func GetSquadMovementSpeed(squadID ecs.EntityID, squadmanager *common.EntityManager) int {
	speed, _ := squadMovementSpeed(squadID, squadmanager)
	return speed
}

// GetSquadMovementSpeedOrDefault returns the squad's movement speed, falling back to
// config.Combat.DefaultMovementSpeed only if the squad has no living units. A squad slowed
// to 0 stays at 0.
func GetSquadMovementSpeedOrDefault(squadID ecs.EntityID, manager *common.EntityManager) int {
	speed, ok := squadMovementSpeed(squadID, manager)
	if !ok {
		return config.Combat.DefaultMovementSpeed
	}
	return speed
}

// GetSquadAttackRange returns the longest Attributes.AttackRange among the squad's
// units, never less than melee range (1). Dead units are included, matching what
// combat and the AI have always used for "can this squad reach".
func GetSquadAttackRange(squadID ecs.EntityID, manager *common.EntityManager) int {
	maxRange := 1
	for _, unitID := range GetUnitIDsInSquad(squadID, manager) {
		if attr := getUnitAttributes(unitID, manager); attr != nil && attr.AttackRange > maxRange {
			maxRange = attr.AttackRange
		}
	}
	return maxRange
}

// GetSquadName returns the squad's display name, or "Unknown Squad" if not found.
func GetSquadName(squadID ecs.EntityID, squadmanager *common.EntityManager) string {
	squadEntity := GetSquadEntity(squadID, squadmanager)
	if squadEntity == nil {
		return "Unknown Squad"
	}
	squadData := common.GetComponentType[*SquadData](squadEntity, SquadComponent)
	if squadData == nil {
		return "Unknown Squad"
	}
	return squadData.Name
}

// ========================================
// ATTACK PATTERN QUERIES
// ========================================

// AttackPatternCell holds the names of units that would target a specific defender cell.
type AttackPatternCell struct {
	UnitNames []string
}

// ComputeGenericPatternFiltered computes target cells for a subset of units in the squad.
// If healOnly is true, only heal units are included; if false, only non-heal units are included.
// Returns a [3][3] grid where each cell lists the names of matching units.
func ComputeGenericPatternFiltered(squadID ecs.EntityID, manager *common.EntityManager, healOnly bool) [3][3]AttackPatternCell {
	var pattern [3][3]AttackPatternCell

	unitIDs := GetUnitIDsInSquad(squadID, manager)

	for _, unitID := range unitIDs {
		entity := manager.FindEntityByID(unitID)
		if entity == nil {
			continue
		}

		// Skip dead units
		attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent)
		if attr != nil && attr.CurrentHealth <= 0 {
			continue
		}

		// Need both targeting and grid position data
		if !entity.HasComponent(TargetRowComponent) || !entity.HasComponent(GridPositionComponent) {
			continue
		}
		targetData := common.GetComponentType[*TargetRowData](entity, TargetRowComponent)
		gridPos := common.GetComponentType[*GridPositionData](entity, GridPositionComponent)
		if targetData == nil || gridPos == nil {
			continue
		}

		// Filter by attack type
		isHeal := targetData.AttackType == unitdefs.AttackTypeHeal
		if healOnly != isHeal {
			continue
		}

		unitName := common.GetEntityName(manager, unitID, "Unit")

		cells := computeGenericTargetCells(targetData, gridPos)
		for _, cell := range cells {
			r, c := cell[0], cell[1]
			if r >= 0 && r < SquadGridSize && c >= 0 && c < SquadGridSize {
				pattern[r][c].UnitNames = append(pattern[r][c].UnitNames, unitName)
			}
		}
	}

	return pattern
}

// computeGenericTargetCells returns the defender grid cells a unit would target
// based on its attack type and grid position, assuming a full 3x3 enemy grid.
func computeGenericTargetCells(targetData *TargetRowData, gridPos *GridPositionData) [][2]int {
	switch targetData.AttackType {
	case unitdefs.AttackTypeMeleeRow:
		// Targets front row (row 0), all 3 columns
		return [][2]int{{0, 0}, {0, 1}, {0, 2}}
	case unitdefs.AttackTypeMeleeColumn:
		// Targets column matching attacker's AnchorCol, all 3 rows
		col := gridPos.AnchorCol
		return [][2]int{{0, col}, {1, col}, {2, col}}
	case unitdefs.AttackTypeRanged:
		// Targets row matching attacker's AnchorRow, all 3 columns
		row := gridPos.AnchorRow
		return [][2]int{{row, 0}, {row, 1}, {row, 2}}
	case unitdefs.AttackTypeMagic:
		// Targets exact cells from TargetCells
		return targetData.TargetCells
	case unitdefs.AttackTypeHeal:
		// Same cell-based pattern as magic, but conceptually on own squad
		return targetData.TargetCells
	default:
		return nil
	}
}

// ========================================
// ROLE AND HEALTH QUERIES
// ========================================

// GetSquadPrimaryRole determines the dominant role based on unit composition
// Returns the role with the highest count of units
// Defaults to RoleDPS if no units found or no role data available
func GetSquadPrimaryRole(squadID ecs.EntityID, manager *common.EntityManager) unitdefs.UnitRole {
	unitIDs := GetUnitIDsInSquad(squadID, manager)

	roleCounts := map[unitdefs.UnitRole]int{}

	for _, unitID := range unitIDs {
		entity := manager.FindEntityByID(unitID)
		if entity == nil {
			continue
		}

		roleData := common.GetComponentType[*UnitRoleData](entity, UnitRoleComponent)
		if roleData != nil {
			roleCounts[roleData.Role]++
		}
	}

	// Return the role with the highest count. Roles are compared in a fixed
	// order, so a tie always goes the same way (DPS, then Tank, then Support);
	// ranging over the map would let the AI see a different role each run.
	maxRole := unitdefs.RoleDPS // Default
	maxCount := 0
	for _, role := range []unitdefs.UnitRole{unitdefs.RoleDPS, unitdefs.RoleTank, unitdefs.RoleSupport} {
		if count := roleCounts[role]; count > maxCount {
			maxCount = count
			maxRole = role
		}
	}

	return maxRole
}

// GetSquadHealthPercent returns the average HP percentage of alive units in squad (0.0-1.0)
// Returns 0.0 if no alive units found
func GetSquadHealthPercent(squadID ecs.EntityID, manager *common.EntityManager) float64 {
	unitIDs := GetUnitIDsInSquad(squadID, manager)
	if len(unitIDs) == 0 {
		return 0.0
	}

	totalHP := 0.0
	aliveCount := 0

	for _, unitID := range unitIDs {
		attr := GetAliveUnitAttributes(unitID, manager)
		if attr == nil {
			continue
		}

		maxHP := attr.GetMaxHealth()
		if maxHP > 0 {
			totalHP += float64(attr.CurrentHealth) / float64(maxHP)
			aliveCount++
		}
	}

	if aliveCount == 0 {
		return 0.0
	}

	return totalHP / float64(aliveCount)
}
