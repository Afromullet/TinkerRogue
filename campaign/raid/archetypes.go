package raid

import (
	"errors"
	"fmt"
	"log"

	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"
	"game_main/templates"
	"game_main/world/garrisongen"
	"game_main/world/garrisongen/roomtypes"
)

// ArchetypeUnit defines a single unit within a squad archetype.
type ArchetypeUnit struct {
	MonsterType string `json:"monsterType"` // Key into monsterdata.json (looked up via squads.GetTemplateByUnitType)
	GridRow     int    `json:"gridRow"`
	GridCol     int    `json:"gridCol"`
	GridWidth   int    `json:"gridWidth"`  // Default 1
	GridHeight  int    `json:"gridHeight"` // Default 1
	IsLeader    bool   `json:"isLeader"`
}

// SquadArchetype defines a pre-composed garrison squad template.
type SquadArchetype struct {
	Name           string          `json:"name"`
	DisplayName    string          `json:"displayName"`
	Units          []ArchetypeUnit `json:"units"`
	PreferredRooms []string        `json:"preferredRooms"`
}

// GarrisonArchetypes holds all garrison squad compositions. Populated by LoadArchetypeData.
var GarrisonArchetypes []SquadArchetype

type archetypeFile struct {
	Archetypes []SquadArchetype `json:"archetypes"`
}

var archetypeLoader = templates.Loader[archetypeFile]{
	Name:     "raidarchetypes",
	Path:     templates.RaidArchetypesPath,
	Validate: validateArchetypeFile,
}

// LoadArchetypeData reads and validates raidarchetypes.json into GarrisonArchetypes.
func LoadArchetypeData() error {
	file, err := archetypeLoader.Load()
	if err != nil {
		return err
	}
	GarrisonArchetypes = file.Archetypes
	log.Printf("[raid] archetypes loaded: %d", len(GarrisonArchetypes))
	return nil
}

// validateArchetypeFile checks what can be checked from this file alone: names,
// one leader per squad, and that the units fit the 3x3 squad grid without
// standing on each other. ValidateRaidReferences checks what it points at.
func validateArchetypeFile(file *archetypeFile) error {
	var errs []error
	if len(file.Archetypes) == 0 {
		errs = append(errs, errors.New("no archetypes defined"))
	}
	seen := make(map[string]bool)
	for i, arch := range file.Archetypes {
		if arch.Name == "" {
			errs = append(errs, fmt.Errorf("archetype #%d has no name", i))
			continue
		}
		if seen[arch.Name] {
			errs = append(errs, fmt.Errorf("duplicate archetype name %q", arch.Name))
		}
		seen[arch.Name] = true
		if arch.DisplayName == "" {
			errs = append(errs, fmt.Errorf("archetype %q has no displayName", arch.Name))
		}
		if len(arch.Units) == 0 {
			errs = append(errs, fmt.Errorf("archetype %q has no units", arch.Name))
		}

		leaders := 0
		occupied := make(map[[2]int]string)
		for _, unit := range arch.Units {
			if unit.IsLeader {
				leaders++
			}
			width, height := max(unit.GridWidth, 1), max(unit.GridHeight, 1)
			if err := squadcore.ValidateGridPlacement(unit.GridRow, unit.GridCol, width, height); err != nil {
				errs = append(errs, fmt.Errorf("archetype %q: %s: %w", arch.Name, unit.MonsterType, err))
				continue
			}
			for row := unit.GridRow; row < unit.GridRow+height; row++ {
				for col := unit.GridCol; col < unit.GridCol+width; col++ {
					cell := [2]int{row, col}
					if other, taken := occupied[cell]; taken {
						errs = append(errs, fmt.Errorf("archetype %q: %s and %s both stand on cell (%d, %d)",
							arch.Name, other, unit.MonsterType, row, col))
					}
					occupied[cell] = unit.MonsterType
				}
			}
		}
		if leaders != 1 {
			errs = append(errs, fmt.Errorf("archetype %q has %d leaders, want exactly 1", arch.Name, leaders))
		}
	}
	return errors.Join(errs...)
}

// ValidateRaidReferences checks the raid data against the data it refers to:
// archetype units must be known unit types with the footprint the unit really
// has, preferred rooms must be garrison room types, and every archetype named in
// raidconfig.json must exist. Run it after the unit templates, the archetypes
// and the raid config are loaded.
func ValidateRaidReferences() error {
	var errs []error
	for _, arch := range GarrisonArchetypes {
		for _, unit := range arch.Units {
			template := unitdefs.GetTemplateByUnitType(unit.MonsterType)
			if template == nil {
				errs = append(errs, fmt.Errorf("archetype %q uses unknown unit type %q", arch.Name, unit.MonsterType))
				continue
			}
			width, height := max(unit.GridWidth, 1), max(unit.GridHeight, 1)
			if width != max(template.GridWidth, 1) || height != max(template.GridHeight, 1) {
				errs = append(errs, fmt.Errorf("archetype %q gives %s a %dx%d footprint, but the unit is %dx%d",
					arch.Name, unit.MonsterType, width, height, max(template.GridWidth, 1), max(template.GridHeight, 1)))
			}
		}
		for _, room := range arch.PreferredRooms {
			if !roomtypes.Valid[room] {
				errs = append(errs, fmt.Errorf("archetype %q prefers %q, which is not a garrison room type", arch.Name, room))
			}
		}
	}

	if RaidConfig != nil {
		if RaidConfig.Raid.DefaultFloorCount > garrisongen.FloorCount() {
			errs = append(errs, fmt.Errorf("raidconfig raid.defaultFloorCount is %d, but mapgenconfig garrison_raid defines only %d floors",
				RaidConfig.Raid.DefaultFloorCount, garrisongen.FloorCount()))
		}

		lists := []struct {
			name  string
			names []string
		}{
			{"criticalPathArchetypes", RaidConfig.ArchetypeAssignment.CriticalPathArchetypes},
			{"branchArchetypes", RaidConfig.ArchetypeAssignment.BranchArchetypes},
			{"eliteArchetypes", RaidConfig.ArchetypeAssignment.EliteArchetypes},
			{"reserveArchetypes", RaidConfig.ArchetypeAssignment.ReserveArchetypes},
		}
		for _, list := range lists {
			for _, name := range list.names {
				if GetArchetype(name) == nil {
					errs = append(errs, fmt.Errorf("raidconfig archetypeAssignment.%s names %q, which is not in raidarchetypes.json", list.name, name))
				}
			}
		}
	}
	return errors.Join(errs...)
}

// GetArchetype finds a squad archetype by name. Returns nil if not found.
func GetArchetype(name string) *SquadArchetype {
	for i := range GarrisonArchetypes {
		if GarrisonArchetypes[i].Name == name {
			return &GarrisonArchetypes[i]
		}
	}
	return nil
}
