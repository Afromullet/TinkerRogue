package squadcore

import (
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/squads/unitdefs"
	"game_main/tactical/squads/unitprogression"
	"game_main/templates"
	"log"

	"github.com/bytearena/ecs"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

// CreateUnitEntity creates a unit that belongs to no squad yet (a purchased or
// benched unit), with its sprite loaded.
func CreateUnitEntity(squadmanager *common.EntityManager, unit unitdefs.UnitTemplate) (*ecs.Entity, error) {
	return buildUnit(squadmanager, unit, coords.LogicalPosition{}, true)
}

// buildUnit is the one place a unit entity is made from a template. Every path
// that creates a unit (purchase, starting roster, squad creation in the game, the
// combat simulator, tests) goes through it, so all of them produce the same
// components from the same template fields.
//
// The entity gets a generated name, a position component (not registered with
// the position system; squads own map presence), a copy of template.Attributes,
// and the squad-specific components from ApplyUnitComponents. If loadSprite is
// set and the template names an image, the sprite is loaded; a sprite that fails
// to load is logged and the unit is still created. Headless callers pass false
// and get a complete unit without touching image files.
func buildUnit(manager *common.EntityManager, unit unitdefs.UnitTemplate, pos coords.LogicalPosition, loadSprite bool) (*ecs.Entity, error) {
	width, height := unit.Footprint()
	if width > SquadGridSize {
		return nil, fmt.Errorf("invalid grid width %d for unit %s: must be 1-%d", width, unit.UnitType, SquadGridSize)
	}
	if height > SquadGridSize {
		return nil, fmt.Errorf("invalid grid height %d for unit %s: must be 1-%d", height, unit.UnitType, SquadGridSize)
	}

	attributes := unit.Attributes

	unitEntity := manager.World.NewEntity()
	unitEntity.AddComponent(common.NameComponent, &common.Name{NameStr: templates.GenerateName("default", unit.UnitType)})
	unitEntity.AddComponent(common.PositionComponent, &pos)
	unitEntity.AddComponent(common.AttributeComponent, &attributes)

	if loadSprite {
		if imagePath := unit.SpritePath(); imagePath != "" {
			img, _, err := ebitenutil.NewImageFromFile(imagePath)
			if err != nil {
				log.Printf("Warning: Could not load image for unit %s at %s: %v\n", unit.UnitType, imagePath, err)
			} else {
				unitEntity.AddComponent(common.RenderableComponent, &common.Renderable{
					Image:   img,
					Visible: true,
				})
			}
		}
	}

	// Add all squad-specific components from template
	ApplyUnitComponents(unitEntity, unit, 0, 0)

	return unitEntity, nil
}

// ApplyUnitComponents adds all squad-specific components to an entity from a UnitTemplate.
// anchorRow/anchorCol set the initial grid position (0,0 for roster units, actual position for bulk creation).
// This is the single source of truth for unit component composition.
func ApplyUnitComponents(entity *ecs.Entity, template unitdefs.UnitTemplate, anchorRow, anchorCol int) {
	width, height := template.Footprint()

	entity.AddComponent(UnitTypeComponent, &UnitTypeData{
		UnitType: template.UnitType,
	})

	entity.AddComponent(GridPositionComponent, &GridPositionData{
		AnchorRow:  anchorRow,
		AnchorCol:  anchorCol,
		CellWidth:  width,
		CellHeight: height,
	})

	entity.AddComponent(UnitRoleComponent, &UnitRoleData{
		Role: template.Role,
	})

	entity.AddComponent(TargetRowComponent, &TargetRowData{
		AttackType:  template.AttackType,
		TargetCells: template.TargetCells,
	})

	if template.CoverValue > 0 {
		entity.AddComponent(CoverComponent, &CoverData{
			CoverValue:     template.CoverValue,
			CoverRange:     template.CoverRange,
			RequiresActive: template.RequiresActive,
		})
	}

	entity.AddComponent(unitprogression.ExperienceComponent, &unitprogression.ExperienceData{
		Level:         1,
		CurrentXP:     0,
		XPToNextLevel: 100,
	})

	entity.AddComponent(unitprogression.StatGrowthComponent, &unitprogression.StatGrowthData{
		Strength:   template.StatGrowths.Strength,
		Dexterity:  template.StatGrowths.Dexterity,
		Magic:      template.StatGrowths.Magic,
		Leadership: template.StatGrowths.Leadership,
		Armor:      template.StatGrowths.Armor,
		Weapon:     template.StatGrowths.Weapon,
	})
}
