package templates

import (
	"strings"
	"testing"
)

// Each case breaks one rule in otherwise valid data and expects the validator to
// name the problem. A typo in a data file should stop the game at boot with a
// message that points at the entry, not surface later as odd behaviour.

func wantError(t *testing.T, name string, err error, fragment string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: accepted, want an error mentioning %q", name, fragment)
		return
	}
	if !strings.Contains(err.Error(), fragment) {
		t.Errorf("%s: error %q does not mention %q", name, err, fragment)
	}
}

func validMonster() JSONMonster {
	return JSONMonster{
		UnitType: "Knight", ImageName: "knight.png", Width: 1, Height: 1,
		Role: "Tank", AttackType: "MeleeRow", AttackRange: 1, MovementSpeed: 3, Cost: 10,
	}
}

func TestValidateMonsters(t *testing.T) {
	if err := validateMonsters(&MonstersData{Monsters: []JSONMonster{validMonster()}}); err != nil {
		t.Fatalf("valid monster rejected: %v", err)
	}

	cases := []struct {
		name     string
		mutate   func(m *JSONMonster)
		fragment string
	}{
		{"no unit type", func(m *JSONMonster) { m.UnitType = "" }, "no unitType"},
		{"no image", func(m *JSONMonster) { m.ImageName = "" }, "imgname"},
		{"too wide", func(m *JSONMonster) { m.Width = 4 }, "width and height"},
		{"negative stat", func(m *JSONMonster) { m.Attributes.Armor = -1 }, "attributes"},
		{"cover above 1", func(m *JSONMonster) { m.CoverValue = 1.5 }, "coverValue"},
		{"no range", func(m *JSONMonster) { m.AttackRange = 0 }, "attackRange"},
		{"no speed", func(m *JSONMonster) { m.MovementSpeed = 0 }, "movementSpeed"},
		{"negative cost", func(m *JSONMonster) { m.Cost = -5 }, "cost"},
	}
	for _, tc := range cases {
		m := validMonster()
		tc.mutate(&m)
		wantError(t, tc.name, validateMonsters(&MonstersData{Monsters: []JSONMonster{m}}), tc.fragment)
	}

	wantError(t, "duplicate", validateMonsters(&MonstersData{Monsters: []JSONMonster{validMonster(), validMonster()}}), "duplicate unitType")
	wantError(t, "empty file", validateMonsters(&MonstersData{}), "no monsters")
}

func TestValidateSpells(t *testing.T) {
	damage := SpellDefinition{ID: "spark", Name: "Spark", ManaCost: 5, Damage: 8, TargetType: TargetSingleSquad, EffectType: EffectDamage}
	buff := SpellDefinition{
		ID: "rally", Name: "Rally", ManaCost: 5, TargetType: TargetSingleSquad, EffectType: EffectBuff,
		Duration: 2, StatModifiers: []SpellStatModifier{{Stat: "strength", Modifier: 2}},
	}
	area := SpellDefinition{
		ID: "fireball", Name: "Fireball", ManaCost: 9, Damage: 6, TargetType: TargetAoETile, EffectType: EffectDamage,
		Shape: &JSONTargetArea{Type: "Circle", Size: 1},
	}
	if err := validateSpells(&spellDataFile{Spells: []SpellDefinition{damage, buff, area}}); err != nil {
		t.Fatalf("valid spells rejected: %v", err)
	}

	cases := []struct {
		name     string
		spell    SpellDefinition
		mutate   func(s *SpellDefinition)
		fragment string
	}{
		{"no id", damage, func(s *SpellDefinition) { s.ID = "" }, "no id"},
		{"no name", damage, func(s *SpellDefinition) { s.Name = "" }, "name is required"},
		{"negative mana", damage, func(s *SpellDefinition) { s.ManaCost = -1 }, "manaCost"},
		{"target type typo", damage, func(s *SpellDefinition) { s.TargetType = "singel" }, "targetType"},
		{"effect type typo", damage, func(s *SpellDefinition) { s.EffectType = "dmg" }, "effectType"},
		{"damage spell without damage", damage, func(s *SpellDefinition) { s.Damage = 0 }, "needs damage"},
		{"buff without modifiers", buff, func(s *SpellDefinition) { s.StatModifiers = nil }, "stat modifier"},
		{"buff without duration", buff, func(s *SpellDefinition) { s.Duration = 0 }, "duration"},
		{"zero modifier", buff, func(s *SpellDefinition) { s.StatModifiers = []SpellStatModifier{{Stat: "armor"}} }, "non-zero"},
		{"aoe without shape", area, func(s *SpellDefinition) { s.Shape = nil }, "needs a shape"},
		{"single target with shape", damage, func(s *SpellDefinition) { s.Shape = &JSONTargetArea{Type: "Circle", Size: 1} }, "must not have a shape"},
	}
	for _, tc := range cases {
		spell := tc.spell
		tc.mutate(&spell)
		wantError(t, tc.name, validateSpells(&spellDataFile{Spells: []SpellDefinition{spell}}), tc.fragment)
	}
	wantError(t, "duplicate", validateSpells(&spellDataFile{Spells: []SpellDefinition{damage, damage}}), "duplicate id")
}

func TestValidateArtifactFile(t *testing.T) {
	minor := ArtifactDefinition{ID: "iron_bulwark", Name: "Iron Bulwark", Tier: ArtifactTierMinor, StatModifiers: []ArtifactStatModifier{{Stat: "armor", Modifier: 2}}}
	major := ArtifactDefinition{ID: "twin_strike", Name: "Twin Strike Banner", Tier: ArtifactTierMajor}
	if err := validateArtifactFile(&artifactDataFile{Artifacts: []ArtifactDefinition{minor}}, ArtifactTierMinor); err != nil {
		t.Fatalf("valid minor artifact rejected: %v", err)
	}
	if err := validateArtifactFile(&artifactDataFile{Artifacts: []ArtifactDefinition{major}}, ArtifactTierMajor); err != nil {
		t.Fatalf("valid major artifact rejected: %v", err)
	}

	wantError(t, "major in the minor file", validateArtifactFile(&artifactDataFile{Artifacts: []ArtifactDefinition{major}}, ArtifactTierMinor), "tier")
	noMods := minor
	noMods.StatModifiers = nil
	wantError(t, "minor without modifiers", validateArtifactFile(&artifactDataFile{Artifacts: []ArtifactDefinition{noMods}}, ArtifactTierMinor), "stat modifier")
	noName := minor
	noName.Name = ""
	wantError(t, "no name", validateArtifactFile(&artifactDataFile{Artifacts: []ArtifactDefinition{noName}}, ArtifactTierMinor), "name is required")
	wantError(t, "duplicate", validateArtifactFile(&artifactDataFile{Artifacts: []ArtifactDefinition{minor, minor}}, ArtifactTierMinor), "duplicate id")
}

func TestValidateUnitSpells_ChecksMonstersAndSpells(t *testing.T) {
	savedMonsters, savedSpells := MonsterTemplates, SpellRegistry
	defer func() { MonsterTemplates, SpellRegistry = savedMonsters, savedSpells }()
	MonsterTemplates = []JSONMonster{{UnitType: "Wizard"}}
	SpellRegistry = map[SpellID]*SpellDefinition{"spark": {ID: "spark"}}

	valid := &jsonUnitSpellFile{UnitSpells: []jsonUnitSpellMapping{{UnitType: "Wizard", Spells: []SpellID{"spark"}}}}
	if err := validateUnitSpells(valid); err != nil {
		t.Fatalf("valid mapping rejected: %v", err)
	}
	wantError(t, "unknown spell", validateUnitSpells(&jsonUnitSpellFile{UnitSpells: []jsonUnitSpellMapping{
		{UnitType: "Wizard", Spells: []SpellID{"sparkk"}}}}), "unknown spell")
	wantError(t, "unknown unit type", validateUnitSpells(&jsonUnitSpellFile{UnitSpells: []jsonUnitSpellMapping{
		{UnitType: "Wizzard", Spells: []SpellID{"spark"}}}}), "not in the monster data")
	wantError(t, "listed twice", validateUnitSpells(&jsonUnitSpellFile{UnitSpells: []jsonUnitSpellMapping{
		{UnitType: "Wizard", Spells: []SpellID{"spark"}}, {UnitType: "Wizard", Spells: []SpellID{"spark"}}}}), "listed twice")
}

func TestValidateCrossReferences(t *testing.T) {
	savedConfig, savedSetup, savedSpells := GameConfig, InitialSetupTemplate, SpellRegistry
	defer func() { GameConfig, InitialSetupTemplate, SpellRegistry = savedConfig, savedSetup, savedSpells }()

	GameConfig = JSONGameConfig{}
	GameConfig.Display.MapWidth, GameConfig.Display.MapHeight = 100, 80
	GameConfig.Commander.StartingSpells = []string{"spark"}
	SpellRegistry = map[SpellID]*SpellDefinition{"spark": {ID: "spark"}}
	InitialSetupTemplate = JSONInitialSetup{}
	InitialSetupTemplate.Factions.FallbackPositions = []JSONFactionPos{{X: 99, Y: 79}}
	if err := validateCrossReferences(); err != nil {
		t.Fatalf("valid references rejected: %v", err)
	}

	GameConfig.Commander.StartingSpells = []string{"sparkle"}
	wantError(t, "unknown starting spell", validateCrossReferences(), "unknown spell")
	GameConfig.Commander.StartingSpells = []string{"spark"}

	// The shipped file had a fallback position at x=120 on a 100-wide map.
	InitialSetupTemplate.Factions.FallbackPositions = []JSONFactionPos{{X: 120, Y: 65}}
	wantError(t, "position off the map", validateCrossReferences(), "outside the 100x80 map")
}
