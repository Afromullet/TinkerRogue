package worldgen

import "testing"

// The shipped file configures every registered generator.
func TestLoadConfig_ConfiguresTheRegisteredGenerators(t *testing.T) {
	if roomsCorridorsGenerator.config.MaxRooms <= 0 {
		t.Errorf("rooms_corridors not configured: %+v", roomsCorridorsGenerator.config)
	}
	if cavernGenerator.config.MaxChamberRadius <= 0 {
		t.Errorf("cavern not configured: %+v", cavernGenerator.config)
	}
	if overworldGenerator.config.ElevationOctaves <= 0 {
		t.Errorf("overworld not configured: %+v", overworldGenerator.config)
	}
	if GetGenerator("cavern") != cavernGenerator {
		t.Error("GetGenerator(cavern) is not the configured generator")
	}
}

// A section left out of the file is all zeros, which must not pass.
func TestValidateMapGenFile_RejectsMissingAndInvalidSections(t *testing.T) {
	if err := validateMapGenFile(&mapGenFile{}); err == nil {
		t.Fatal("an empty file passed validation")
	}

	rooms := roomsCorridorsGenerator.config
	rooms.MinRoomSize = rooms.MaxRoomSize + 1
	if err := validateRoomsCorridorsConfig(rooms); err == nil {
		t.Error("minRoomSize above maxRoomSize passed validation")
	}

	cavern := cavernGenerator.config
	cavern.FillDensity = 1.5
	if err := validateCavernConfig(cavern); err == nil {
		t.Error("fillDensity above 1 passed validation")
	}

	overworld := overworldGenerator.config
	overworld.WaterThresh = overworld.MountainThresh
	if err := validateOverworldConfig(overworld); err == nil {
		t.Error("waterThresh equal to mountainThresh passed validation")
	}
}
