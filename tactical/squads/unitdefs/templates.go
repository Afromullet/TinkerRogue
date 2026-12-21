package unitdefs

import (
	"fmt"
	"path/filepath"

	"game_main/core/common"
	"game_main/core/config"
	"game_main/tactical/squads/unitprogression"
	"game_main/templates"
)

// UnitTemplate describes a kind of unit: its stats, footprint, role and attack.
// It says nothing about where a unit stands in a squad or whether it leads one;
// that belongs to the squad being built (squadcore.UnitPlacement).
//
// Attributes is the only stat block. Callers that need a variant (a leader with
// more Leadership, say) change it on their copy of the template and the unit
// builder uses exactly what it is given.
type UnitTemplate struct {
	UnitType   string
	Attributes common.Attributes
	ImageName  string   // Sprite file name under the creatures asset directory ("" = no sprite)
	GridWidth  int      // Width in cells (1-3), defaults to 1
	GridHeight int      // Height in cells (1-3), defaults to 1
	Role       UnitRole // Tank, DPS, Support

	// Targeting fields
	AttackType  AttackType // MeleeRow, MeleeColumn, Ranged, or Magic
	TargetCells [][2]int   // For magic: pattern cells

	CoverValue     float64                        // Damage reduction provided (0.0-1.0, 0 = no cover)
	CoverRange     int                            // Rows behind that receive cover (1-3)
	RequiresActive bool                           // If true, dead/stunned units don't provide cover
	Cost           int                            // Gold cost to purchase this unit
	StatGrowths    unitprogression.StatGrowthData // Per-stat growth rates for leveling
}

// SpritePath returns the path of the unit's sprite image, or "" if it has none.
func (t UnitTemplate) SpritePath() string {
	if t.ImageName == "" {
		return ""
	}
	return filepath.Join(config.AssetPath("creatures"), t.ImageName)
}

// Footprint returns the unit's size in grid cells, treating unset values as 1.
func (t UnitTemplate) Footprint() (width, height int) {
	width, height = t.GridWidth, t.GridHeight
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	return width, height
}

// Units holds all loaded unit templates from JSON
var Units = make([]UnitTemplate, 0, len(templates.MonsterTemplates))

// CreateUnitTemplates creates a UnitTemplate from JSON monster data
func CreateUnitTemplates(monsterData templates.JSONMonster) (UnitTemplate, error) {
	if monsterData.UnitType == "" {
		return UnitTemplate{}, fmt.Errorf("unit type cannot be empty")
	}

	if monsterData.Width < 1 || monsterData.Width > 3 {
		return UnitTemplate{}, fmt.Errorf("unit width must be 1-3, got %d for %s", monsterData.Width, monsterData.UnitType)
	}

	if monsterData.Height < 1 || monsterData.Height > 3 {
		return UnitTemplate{}, fmt.Errorf("unit height must be 1-3, got %d for %s", monsterData.Height, monsterData.UnitType)
	}

	role, err := GetRole(monsterData.Role)
	if err != nil {
		return UnitTemplate{}, fmt.Errorf("invalid role for %s: %w", monsterData.UnitType, err)
	}

	attackType, err := GetAttackType(monsterData.AttackType)
	if err != nil {
		return UnitTemplate{}, fmt.Errorf("invalid attack type for %s: %w", monsterData.UnitType, err)
	}

	growths := unitprogression.StatGrowthData{
		Strength:   unitprogression.GrowthGrade(monsterData.StatGrowths.Strength),
		Dexterity:  unitprogression.GrowthGrade(monsterData.StatGrowths.Dexterity),
		Magic:      unitprogression.GrowthGrade(monsterData.StatGrowths.Magic),
		Leadership: unitprogression.GrowthGrade(monsterData.StatGrowths.Leadership),
		Armor:      unitprogression.GrowthGrade(monsterData.StatGrowths.Armor),
		Weapon:     unitprogression.GrowthGrade(monsterData.StatGrowths.Weapon),
	}

	// Attributes is the only home for movement speed and attack range, so stat
	// effects (which modify Attributes) reach movement and targeting.
	attributes := monsterData.Attributes.NewAttributesFromJson()
	attributes.AttackRange = monsterData.AttackRange
	attributes.MovementSpeed = monsterData.MovementSpeed

	unit := UnitTemplate{
		UnitType:       monsterData.UnitType,
		Attributes:     attributes,
		ImageName:      monsterData.ImageName,
		GridWidth:      monsterData.Width,
		GridHeight:     monsterData.Height,
		Role:           role,
		AttackType:     attackType,
		TargetCells:    monsterData.TargetCells,
		CoverValue:     monsterData.CoverValue,
		CoverRange:     monsterData.CoverRange,
		RequiresActive: monsterData.RequiresActive,
		Cost:           monsterData.Cost,
		StatGrowths:    growths,
	}

	return unit, nil
}

// InitUnitTemplatesFromJSON reads the JSON file to create UnitTemplates
func InitUnitTemplatesFromJSON() error {
	Units = Units[:0] // Reset to prevent duplicates on reload
	for _, monster := range templates.MonsterTemplates {
		unit, err := CreateUnitTemplates(monster)
		if err != nil {
			return fmt.Errorf("failed to create unit from %s: %w", monster.UnitType, err)
		}
		if err := validateGrowthGrades(unit); err != nil {
			return err
		}
		Units = append(Units, unit)
	}
	return nil
}

// validateGrowthGrades checks that a unit from the monster data has a growth
// grade for every stat. A missing or misspelled grade would mean that stat never
// grows, with nothing to say why.
func validateGrowthGrades(unit UnitTemplate) error {
	grades := []struct {
		stat  string
		grade unitprogression.GrowthGrade
	}{
		{"strength", unit.StatGrowths.Strength}, {"dexterity", unit.StatGrowths.Dexterity},
		{"magic", unit.StatGrowths.Magic}, {"leadership", unit.StatGrowths.Leadership},
		{"armor", unit.StatGrowths.Armor}, {"weapon", unit.StatGrowths.Weapon},
	}
	for _, g := range grades {
		if !unitprogression.IsValidGrade(g.grade) {
			return fmt.Errorf("invalid %s growth grade %q for %s, expected S, A, B, C, D, E or F", g.stat, g.grade, unit.UnitType)
		}
	}
	return nil
}

// GetTemplateByUnitType finds a unit template by its unit type.
// Returns nil if no template with the given unit type is found.
func GetTemplateByUnitType(unitType string) *UnitTemplate {
	for i := range Units {
		if Units[i].UnitType == unitType {
			return &Units[i]
		}
	}
	return nil
}
