package garrisongen

import (
	"os"
	"testing"

	"game_main/core/config"
)

// TestMain loads the garrison_raid section of the real mapgenconfig.json.
// go test runs with the package directory as the working directory.
func TestMain(m *testing.M) {
	config.SetAssetRoot("../../resources/assets")
	if err := LoadConfig(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestLoadConfig_EveryFloorBuildsADAG(t *testing.T) {
	if FloorCount() == 0 {
		t.Fatal("no floors loaded")
	}
	for floor := 1; floor <= FloorCount(); floor++ {
		dag := BuildGarrisonDAG(floor)
		scaling := garrisonFloorScaling[floor]
		if len(dag.Nodes) < scaling.MinCriticalPath {
			t.Errorf("floor %d: %d rooms, want at least the critical path of %d", floor, len(dag.Nodes), scaling.MinCriticalPath)
		}
	}
}

func TestValidateGarrisonFile(t *testing.T) {
	valid := func() *garrisonFile {
		f := &garrisonFile{}
		f.Generators.GarrisonRaid.FloorScaling = []FloorScalingEntry{
			{Floor: 1, MinCriticalPath: 3, MaxCriticalPath: 4, MinTotalRooms: 6, MaxTotalRooms: 8, AllowedTypes: []string{GarrisonRoomGuardPost, GarrisonRoomRestRoom}},
			{Floor: 2, MinCriticalPath: 3, MaxCriticalPath: 4, MinTotalRooms: 6, MaxTotalRooms: 8, AllowedTypes: []string{GarrisonRoomBarracks}},
		}
		return f
	}
	if err := validateGarrisonFile(valid()); err != nil {
		t.Fatalf("valid file rejected: %v", err)
	}

	cases := map[string]func(f *garrisonFile){
		"no floors":            func(f *garrisonFile) { f.Generators.GarrisonRaid.FloorScaling = nil },
		"gap in floor numbers": func(f *garrisonFile) { f.Generators.GarrisonRaid.FloorScaling[1].Floor = 3 },
		"min above max":        func(f *garrisonFile) { f.Generators.GarrisonRaid.FloorScaling[0].MinCriticalPath = 9 },
		"unknown room type":    func(f *garrisonFile) { f.Generators.GarrisonRaid.FloorScaling[0].AllowedTypes = []string{"dungeon"} },
		"no combat room type": func(f *garrisonFile) {
			f.Generators.GarrisonRaid.FloorScaling[0].AllowedTypes = []string{GarrisonRoomRestRoom}
		},
	}
	for name, breakIt := range cases {
		f := valid()
		breakIt(f)
		if err := validateGarrisonFile(f); err == nil {
			t.Errorf("%s: passed validation", name)
		}
	}
}
