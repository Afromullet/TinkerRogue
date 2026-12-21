package garrisongen

import (
	"errors"
	"fmt"
	"log"

	"game_main/templates"
	"game_main/world/garrisongen/roomtypes"
)

// FloorScalingEntry defines per-floor generation parameters. The table of them
// is the garrison_raid section of mapgenconfig.json; there is no copy in code.
type FloorScalingEntry struct {
	Floor           int      `json:"floor"`
	MinCriticalPath int      `json:"minCritPath"`
	MaxCriticalPath int      `json:"maxCritPath"`
	MinTotalRooms   int      `json:"minTotal"`
	MaxTotalRooms   int      `json:"maxTotal"`
	AllowedTypes    []string `json:"allowedTypes"`
}

// garrisonFile is the part of mapgenconfig.json this package owns.
type garrisonFile struct {
	Generators struct {
		GarrisonRaid struct {
			FloorScaling []FloorScalingEntry `json:"floorScaling"`
		} `json:"garrison_raid"`
	} `json:"generators"`
}

var garrisonLoader = templates.Loader[garrisonFile]{
	Name:     "mapgen garrison_raid",
	Path:     templates.MapGenConfigPath,
	Validate: validateGarrisonFile,
}

// garrisonFloorScaling is the loaded table, keyed by floor number (1..FloorCount).
var garrisonFloorScaling map[int]FloorScalingEntry

// LoadConfig reads and validates the garrison_raid section of mapgenconfig.json.
// setup/gamedata.LoadGameData runs it at boot.
func LoadConfig() error {
	file, err := garrisonLoader.Load()
	if err != nil {
		return err
	}
	entries := file.Generators.GarrisonRaid.FloorScaling
	scaling := make(map[int]FloorScalingEntry, len(entries))
	for _, entry := range entries {
		scaling[entry.Floor] = entry
	}
	garrisonFloorScaling = scaling
	log.Printf("[garrisongen] floor scaling loaded: %d floors", len(scaling))
	return nil
}

// FloorCount returns how many floors the data defines (floors 1..FloorCount).
func FloorCount() int {
	return len(garrisonFloorScaling)
}

func validateGarrisonFile(file *garrisonFile) error {
	var errs []error
	entries := file.Generators.GarrisonRaid.FloorScaling
	if len(entries) == 0 {
		errs = append(errs, errors.New("garrison_raid.floorScaling must define at least floor 1"))
	}
	for i, fs := range entries {
		// Floors are listed in order from 1 with no gaps, so "floor N" always exists
		// for every N up to the number of entries.
		if fs.Floor != i+1 {
			errs = append(errs, fmt.Errorf("garrison_raid.floorScaling[%d] is floor %d, want %d", i, fs.Floor, i+1))
		}
		if fs.MinCriticalPath < 1 || fs.MinCriticalPath > fs.MaxCriticalPath {
			errs = append(errs, fmt.Errorf("garrison_raid floor %d: need 1 <= minCritPath <= maxCritPath, got %d and %d",
				fs.Floor, fs.MinCriticalPath, fs.MaxCriticalPath))
		}
		if fs.MinTotalRooms < 1 || fs.MinTotalRooms > fs.MaxTotalRooms {
			errs = append(errs, fmt.Errorf("garrison_raid floor %d: need 1 <= minTotal <= maxTotal, got %d and %d",
				fs.Floor, fs.MinTotalRooms, fs.MaxTotalRooms))
		}
		for _, t := range fs.AllowedTypes {
			if !roomtypes.Valid[t] {
				errs = append(errs, fmt.Errorf("garrison_raid floor %d: invalid room type %q", fs.Floor, t))
			}
		}
		// The critical path is built from combat rooms
		if len(filterCombatTypes(fs.AllowedTypes)) == 0 {
			errs = append(errs, fmt.Errorf("garrison_raid floor %d: allowedTypes needs at least one combat room type", fs.Floor))
		}
	}
	return errors.Join(errs...)
}
