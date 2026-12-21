package raid

import (
	"strings"
	"testing"
)

func expectValidationError(t *testing.T, name string, err error, fragment string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: accepted, want an error mentioning %q", name, fragment)
		return
	}
	if !strings.Contains(err.Error(), fragment) {
		t.Errorf("%s: error %q does not mention %q", name, err, fragment)
	}
}

// The shipped config is valid (TestMain loaded it). Each case breaks one value.
func TestValidateRaidConfig(t *testing.T) {
	if err := validateRaidConfig(RaidConfig); err != nil {
		t.Fatalf("shipped raid config rejected: %v", err)
	}

	cases := []struct {
		name     string
		mutate   func(cfg *RaidConfiguration)
		fragment string
	}{
		{"no floors", func(c *RaidConfiguration) { c.Raid.DefaultFloorCount = 0 }, "raid.defaultFloorCount"},
		{"deploy more than brought", func(c *RaidConfiguration) { c.Raid.MaxDeployedPerEncounter = c.Raid.MaxPlayerSquads + 1 }, "maxDeployedPerEncounter"},
		{"recovery above 100", func(c *RaidConfiguration) { c.Recovery.RestRoomHPPercent = 150 }, "recovery.restRoomHPPercent"},
		{"no alert levels", func(c *RaidConfiguration) { c.Alert.Levels = nil }, "alert.levels"},
		{"alert level gap", func(c *RaidConfiguration) {
			c.Alert.Levels = append([]AlertLevelConfig(nil), c.Alert.Levels...)
			c.Alert.Levels[1].Level = 5
		}, "alert.levels[1]"},
		{"thresholds go down", func(c *RaidConfiguration) {
			c.Alert.Levels = append([]AlertLevelConfig(nil), c.Alert.Levels...)
			c.Alert.Levels[2].EncounterThreshold = 1
		}, "lower than the level before"},
		{"no reserve archetypes", func(c *RaidConfiguration) { c.ArchetypeAssignment.ReserveArchetypes = nil }, "reserveArchetypes"},
		{"no arcana", func(c *RaidConfiguration) { c.Rewards.BaseArcanaPerRoom = 0 }, "rewards.baseArcanaPerRoom"},
	}
	for _, tc := range cases {
		cfg := *RaidConfig
		tc.mutate(&cfg)
		expectValidationError(t, tc.name, validateRaidConfig(&cfg), tc.fragment)
	}
}

func TestValidateArchetypeFile(t *testing.T) {
	if err := validateArchetypeFile(&archetypeFile{Archetypes: GarrisonArchetypes}); err != nil {
		t.Fatalf("shipped archetypes rejected: %v", err)
	}

	squad := func(units ...ArchetypeUnit) *archetypeFile {
		return &archetypeFile{Archetypes: []SquadArchetype{{Name: "test", DisplayName: "Test", Units: units}}}
	}
	leader := ArchetypeUnit{MonsterType: "Knight", GridRow: 0, GridCol: 0, IsLeader: true}

	// The shipped shield_wall and orc_vanguard had this: a 2x2 unit at (0,0) and
	// another unit at (1,1), so the second was silently dropped when the squad was built.
	expectValidationError(t, "overlap",
		validateArchetypeFile(squad(
			ArchetypeUnit{MonsterType: "Ogre", GridRow: 0, GridCol: 0, GridWidth: 2, GridHeight: 2, IsLeader: true},
			ArchetypeUnit{MonsterType: "Archer", GridRow: 1, GridCol: 1},
		)), "both stand on cell (1, 1)")
	expectValidationError(t, "off the grid",
		validateArchetypeFile(squad(leader, ArchetypeUnit{MonsterType: "Ogre", GridRow: 2, GridCol: 2, GridWidth: 2, GridHeight: 2})), "Ogre")
	expectValidationError(t, "no leader",
		validateArchetypeFile(squad(ArchetypeUnit{MonsterType: "Knight"})), "0 leaders")
	expectValidationError(t, "two leaders",
		validateArchetypeFile(squad(leader, ArchetypeUnit{MonsterType: "Knight", GridRow: 1, IsLeader: true})), "2 leaders")
	expectValidationError(t, "no units", validateArchetypeFile(squad()), "no units")
	expectValidationError(t, "duplicate name",
		validateArchetypeFile(&archetypeFile{Archetypes: []SquadArchetype{
			{Name: "a", DisplayName: "A", Units: []ArchetypeUnit{leader}},
			{Name: "a", DisplayName: "A", Units: []ArchetypeUnit{leader}},
		}}), "duplicate archetype name")
}

// raidconfig.json names archetypes; a name that is not in raidarchetypes.json
// used to produce a room with no garrison.
func TestValidateRaidReferences_UnknownArchetypeName(t *testing.T) {
	saved := RaidConfig.ArchetypeAssignment.EliteArchetypes
	defer func() { RaidConfig.ArchetypeAssignment.EliteArchetypes = saved }()

	RaidConfig.ArchetypeAssignment.EliteArchetypes = []string{"mage_towr"}
	expectValidationError(t, "unknown archetype", ValidateRaidReferences(), `"mage_towr"`)
}
