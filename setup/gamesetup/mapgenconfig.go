package gamesetup

import (
	"game_main/templates"
	"game_main/world/garrisongen"
	"game_main/world/worldgen"
	"game_main/world/worldmapcore"
)

// InitMapGenConfigOverride registers a ConfigOverride hook that creates
// generators with JSON-configured parameters instead of code defaults.
// Must be called after templates.ReadGameData() has loaded the config.
func InitMapGenConfigOverride() {
	cfg := templates.MapGenConfigTemplate
	if cfg == nil {
		return // No JSON config loaded, use code defaults
	}

	worldgen.ConfigOverride = func(name string) worldmapcore.MapGenerator {
		switch name {
		case "rooms_corridors":
			return buildRoomsCorridorsGenerator(cfg)
		case "cavern":
			return buildCavernGenerator(cfg)
		case "overworld":
			return buildOverworldGenerator(cfg)
		default:
			return nil // Unknown generator, fall back to registry
		}
	}

	// Apply garrison data table overrides (these are package-level vars, not per-instance)
	applyGarrisonTableOverrides(cfg)
}

func buildRoomsCorridorsGenerator(cfg *templates.JSONMapGenConfig) worldmapcore.MapGenerator {
	jrc := cfg.Generators.RoomsCorridors
	if jrc == nil {
		return nil
	}

	config := worldgen.DefaultRoomsCorridorsConfig()
	config.MinRoomSize = jrc.MinRoomSize
	config.MaxRoomSize = jrc.MaxRoomSize
	config.MaxRooms = jrc.MaxRooms
	return worldgen.NewRoomsAndCorridorsGenerator(config)
}

func buildCavernGenerator(cfg *templates.JSONMapGenConfig) worldmapcore.MapGenerator {
	jc := cfg.Generators.Cavern
	if jc == nil {
		return nil
	}

	config := worldgen.CavernConfig{
		FillDensity:       jc.FillDensity,
		MinChamberRadius:  jc.MinChamberRadius,
		MaxChamberRadius:  jc.MaxChamberRadius,
		NoiseScale:        jc.NoiseScale,
		ShapeThreshold:    jc.ShapeThreshold,
		CAPassesPhase1:    jc.CAPassesPhase1,
		CAPassesPhase2:    jc.CAPassesPhase2,
		ErosionPasses:     jc.ErosionPasses,
		TunnelBias:        jc.TunnelBias,
		PillarDensity:     jc.PillarDensity,
		StalactiteDensity: jc.StalactiteDensity,
		BorderThickness:   jc.BorderThickness,
		TargetWalkableMin: jc.TargetWalkableMin,
		TargetWalkableMax: jc.TargetWalkableMax,
	}
	return worldgen.NewCavernGenerator(config)
}

func buildOverworldGenerator(cfg *templates.JSONMapGenConfig) worldmapcore.MapGenerator {
	jow := cfg.Generators.Overworld
	if jow == nil {
		return nil
	}

	config := worldgen.StrategicOverworldConfig{
		ElevationOctaves: jow.ElevationOctaves,
		ElevationScale:   jow.ElevationScale,
		MoistureOctaves:  jow.MoistureOctaves,
		MoistureScale:    jow.MoistureScale,
		Persistence:      jow.Persistence,
		Lacunarity:       jow.Lacunarity,
		WaterThresh:      jow.WaterThresh,
		MountainThresh:   jow.MountainThresh,
		ForestMoisture:   jow.ForestMoisture,
		SwampMoisture:    jow.SwampMoisture,
		TownCount:        jow.TownCount,
		TempleCount:      jow.TempleCount,
		GuildHallCount:   jow.GuildHallCount,
		WatchtowerCount:  jow.WatchtowerCount,
		POIMinDistance:   jow.POIMinDistance,
		FactionCount:     jow.FactionCount,
	}
	return worldgen.NewStrategicOverworldGenerator(config)
}

func applyGarrisonTableOverrides(cfg *templates.JSONMapGenConfig) {
	jgr := cfg.Generators.GarrisonRaid
	if jgr == nil {
		return
	}

	// Override floor scaling
	if len(jgr.FloorScaling) > 0 {
		scaling := make(map[int]garrisongen.FloorScalingEntry, len(jgr.FloorScaling))
		for _, fs := range jgr.FloorScaling {
			scaling[fs.Floor] = garrisongen.FloorScalingEntry{
				MinCriticalPath: fs.MinCritPath,
				MaxCriticalPath: fs.MaxCritPath,
				MinTotalRooms:   fs.MinTotal,
				MaxTotalRooms:   fs.MaxTotal,
				AllowedTypes:    fs.AllowedTypes,
			}
		}
		garrisongen.SetGarrisonFloorScaling(scaling)
	}
}
