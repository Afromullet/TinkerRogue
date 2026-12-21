package worldgen

import (
	"errors"
	"fmt"
	"log"

	"game_main/templates"
)

// mapgenconfig.json is the only source of generator parameters. The config
// structs in this package carry the JSON tags and are filled directly from the
// file; there are no code defaults and no copy step. world/garrisongen reads its
// own section (garrison_raid) of the same file.

// mapGenFile is the part of mapgenconfig.json this package owns.
type mapGenFile struct {
	Generators struct {
		RoomsCorridors RoomsCorridorsConfig     `json:"rooms_corridors"`
		Cavern         CavernConfig             `json:"cavern"`
		Overworld      StrategicOverworldConfig `json:"overworld"`
	} `json:"generators"`
}

var mapGenLoader = templates.Loader[mapGenFile]{
	Name:     "mapgen",
	Path:     templates.MapGenConfigPath,
	Validate: validateMapGenFile,
}

// The generators registered by this package. Each registers itself in its
// file's init(); LoadConfig gives them their parameters.
var (
	roomsCorridorsGenerator = &RoomsAndCorridorsGenerator{}
	cavernGenerator         = &CavernGenerator{}
	overworldGenerator      = &StrategicOverworldGenerator{}
)

// LoadConfig reads and validates mapgenconfig.json and configures the registered
// generators from it. setup/gamedata.LoadGameData runs it at boot; a generator
// must not be used before it has run.
func LoadConfig() error {
	file, err := mapGenLoader.Load()
	if err != nil {
		return err
	}
	roomsCorridorsGenerator.config = file.Generators.RoomsCorridors
	cavernGenerator.config = file.Generators.Cavern
	overworldGenerator.config = file.Generators.Overworld
	log.Printf("[worldgen] map generation config loaded")
	return nil
}

func validateMapGenFile(file *mapGenFile) error {
	return errors.Join(
		validateRoomsCorridorsConfig(file.Generators.RoomsCorridors),
		validateCavernConfig(file.Generators.Cavern),
		validateOverworldConfig(file.Generators.Overworld),
	)
}

func validateRoomsCorridorsConfig(rc RoomsCorridorsConfig) error {
	var errs []error
	if rc.MinRoomSize <= 0 || rc.MaxRoomSize <= 0 || rc.MaxRooms <= 0 {
		errs = append(errs, errors.New("rooms_corridors: minRoomSize, maxRoomSize and maxRooms must be positive"))
	}
	if rc.MinRoomSize > rc.MaxRoomSize {
		errs = append(errs, errors.New("rooms_corridors: minRoomSize must be <= maxRoomSize"))
	}
	return errors.Join(errs...)
}

func validateCavernConfig(c CavernConfig) error {
	var errs []error
	fraction := func(name string, value float64) {
		if value < 0 || value > 1 {
			errs = append(errs, fmt.Errorf("cavern: %s must be between 0 and 1, got %v", name, value))
		}
	}
	if c.MinChamberRadius <= 0 || c.MaxChamberRadius <= 0 {
		errs = append(errs, errors.New("cavern: chamber radius must be positive"))
	}
	if c.MinChamberRadius > c.MaxChamberRadius {
		errs = append(errs, errors.New("cavern: minChamberRadius must be <= maxChamberRadius"))
	}
	if c.NoiseScale <= 0 {
		errs = append(errs, errors.New("cavern: noiseScale must be positive"))
	}
	if c.CAPassesPhase1 < 0 || c.CAPassesPhase2 < 0 || c.ErosionPasses < 0 {
		errs = append(errs, errors.New("cavern: pass counts must not be negative"))
	}
	if c.BorderThickness < 0 {
		errs = append(errs, errors.New("cavern: borderThickness must not be negative"))
	}
	fraction("fillDensity", c.FillDensity)
	fraction("shapeThreshold", c.ShapeThreshold)
	fraction("tunnelBias", c.TunnelBias)
	fraction("pillarDensity", c.PillarDensity)
	fraction("stalactiteDensity", c.StalactiteDensity)
	fraction("targetWalkableMin", c.TargetWalkableMin)
	fraction("targetWalkableMax", c.TargetWalkableMax)
	if c.TargetWalkableMin > c.TargetWalkableMax {
		errs = append(errs, errors.New("cavern: targetWalkableMin must be <= targetWalkableMax"))
	}
	return errors.Join(errs...)
}

func validateOverworldConfig(ow StrategicOverworldConfig) error {
	var errs []error
	if ow.ElevationOctaves <= 0 || ow.MoistureOctaves <= 0 {
		errs = append(errs, errors.New("overworld: octaves must be positive"))
	}
	if ow.ElevationScale <= 0 || ow.MoistureScale <= 0 || ow.Persistence <= 0 || ow.Lacunarity <= 0 {
		errs = append(errs, errors.New("overworld: scales, persistence and lacunarity must be positive"))
	}
	for name, value := range map[string]float64{
		"waterThresh": ow.WaterThresh, "mountainThresh": ow.MountainThresh,
		"forestMoisture": ow.ForestMoisture, "swampMoisture": ow.SwampMoisture,
	} {
		if value < 0 || value > 1 {
			errs = append(errs, fmt.Errorf("overworld: %s must be between 0 and 1, got %v", name, value))
		}
	}
	if ow.WaterThresh >= ow.MountainThresh {
		errs = append(errs, errors.New("overworld: waterThresh must be < mountainThresh"))
	}
	if ow.TownCount < 0 || ow.TempleCount < 0 || ow.GuildHallCount < 0 || ow.WatchtowerCount < 0 ||
		ow.POIMinDistance < 0 || ow.FactionCount < 0 {
		errs = append(errs, errors.New("overworld: counts and poiMinDistance must not be negative"))
	}
	return errors.Join(errs...)
}
