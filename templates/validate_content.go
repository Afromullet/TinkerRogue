package templates

import (
	"errors"
	"fmt"
)

// validate_content.go holds the validators for the content files (monsters,
// spells, artifacts, unit spells) and the checks that span more than one file.
//
// What is checked here is what this package owns: required fields, unique IDs,
// numeric ranges, the spell target/effect vocabulary, and references between
// the files this package loads. Vocabulary owned by another package (unit roles
// and attack types, stat names, growth grades, area shapes, perk IDs, squad and
// faction types) is checked by that package after the load, from
// setup/gamedata.LoadGameData, so each list exists once.

func validateMonsters(data *MonstersData) error {
	var errs []error
	if len(data.Monsters) == 0 {
		errs = append(errs, errors.New("no monsters defined"))
	}
	seen := make(map[string]bool, len(data.Monsters))
	for i, m := range data.Monsters {
		if m.UnitType == "" {
			errs = append(errs, fmt.Errorf("monster #%d has no unitType", i))
			continue
		}
		fail := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("monster %q: %s", m.UnitType, fmt.Sprintf(format, args...)))
		}
		if seen[m.UnitType] {
			fail("duplicate unitType")
		}
		seen[m.UnitType] = true

		if m.ImageName == "" {
			fail("imgname is required")
		}
		if m.Width < 1 || m.Width > 3 || m.Height < 1 || m.Height > 3 {
			fail("width and height must be 1-3, got %dx%d", m.Width, m.Height)
		}
		a := m.Attributes
		if a.Strength < 0 || a.Dexterity < 0 || a.Magic < 0 || a.Leadership < 0 || a.Armor < 0 || a.Weapon < 0 {
			fail("attributes must not be negative")
		}
		if m.CoverValue < 0 || m.CoverValue > 1 {
			fail("coverValue must be between 0 and 1, got %v", m.CoverValue)
		}
		if m.CoverRange < 0 {
			fail("coverRange must not be negative, got %d", m.CoverRange)
		}
		if m.AttackRange < 1 {
			fail("attackRange must be at least 1, got %d", m.AttackRange)
		}
		if m.MovementSpeed < 1 {
			fail("movementSpeed must be at least 1, got %d", m.MovementSpeed)
		}
		if m.Cost < 0 {
			fail("cost must not be negative, got %d", m.Cost)
		}
	}
	return errors.Join(errs...)
}

func validateSpells(file *spellDataFile) error {
	var errs []error
	if len(file.Spells) == 0 {
		errs = append(errs, errors.New("no spells defined"))
	}
	seen := make(map[SpellID]bool, len(file.Spells))
	for i := range file.Spells {
		spell := &file.Spells[i]
		if spell.ID == "" {
			errs = append(errs, fmt.Errorf("spell #%d has no id", i))
			continue
		}
		fail := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("spell %q: %s", spell.ID, fmt.Sprintf(format, args...)))
		}
		if seen[spell.ID] {
			fail("duplicate id")
		}
		seen[spell.ID] = true

		if spell.Name == "" {
			fail("name is required")
		}
		if spell.ManaCost < 0 {
			fail("manaCost must not be negative, got %d", spell.ManaCost)
		}
		if spell.UnlockCost < 0 {
			fail("unlockCost must not be negative, got %d", spell.UnlockCost)
		}

		switch spell.TargetType {
		case TargetSingleSquad:
			if spell.Shape != nil {
				fail("a single-target spell must not have a shape")
			}
		case TargetAoETile:
			if spell.Shape == nil {
				fail("an aoe spell needs a shape")
			}
		default:
			fail("targetType %q is not one of %q, %q", spell.TargetType, TargetSingleSquad, TargetAoETile)
		}

		switch spell.EffectType {
		case EffectDamage:
			if spell.Damage <= 0 {
				fail("a damage spell needs damage greater than 0, got %d", spell.Damage)
			}
		case EffectBuff, EffectDebuff:
			if len(spell.StatModifiers) == 0 {
				fail("a %s spell needs at least one stat modifier", spell.EffectType)
			}
			if spell.Duration <= 0 {
				fail("a %s spell needs a duration greater than 0, got %d", spell.EffectType, spell.Duration)
			}
		default:
			fail("effectType %q is not one of %q, %q, %q", spell.EffectType, EffectDamage, EffectBuff, EffectDebuff)
		}

		for _, mod := range spell.StatModifiers {
			if mod.Stat == "" || mod.Modifier == 0 {
				fail("stat modifier %+v needs a stat name and a non-zero modifier", mod)
			}
		}
	}
	return errors.Join(errs...)
}

// validateArtifactFile checks one artifact file. wantTier is the tier that file
// holds: minor artifacts are stat modifiers, major artifacts are behaviors.
func validateArtifactFile(file *artifactDataFile, wantTier string) error {
	var errs []error
	if len(file.Artifacts) == 0 {
		errs = append(errs, errors.New("no artifacts defined"))
	}
	seen := make(map[string]bool, len(file.Artifacts))
	for i, artifact := range file.Artifacts {
		if artifact.ID == "" {
			errs = append(errs, fmt.Errorf("artifact #%d has no id", i))
			continue
		}
		fail := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("artifact %q: %s", artifact.ID, fmt.Sprintf(format, args...)))
		}
		if seen[artifact.ID] {
			fail("duplicate id")
		}
		seen[artifact.ID] = true

		if artifact.Name == "" {
			fail("name is required")
		}
		if artifact.Tier != wantTier {
			fail("tier is %q, but this file holds %q artifacts", artifact.Tier, wantTier)
		}
		if wantTier == ArtifactTierMinor && len(artifact.StatModifiers) == 0 {
			fail("a minor artifact needs at least one stat modifier")
		}
		for _, mod := range artifact.StatModifiers {
			if mod.Stat == "" || mod.Modifier == 0 {
				fail("stat modifier %+v needs a stat name and a non-zero modifier", mod)
			}
		}
	}
	return errors.Join(errs...)
}

// validateUnitSpells checks the unit-to-spell mapping against the spells and
// monsters already loaded.
func validateUnitSpells(file *jsonUnitSpellFile) error {
	var errs []error
	unitTypes := make(map[string]bool, len(MonsterTemplates))
	for _, m := range MonsterTemplates {
		unitTypes[m.UnitType] = true
	}
	seen := make(map[string]bool, len(file.UnitSpells))
	for _, mapping := range file.UnitSpells {
		if seen[mapping.UnitType] {
			errs = append(errs, fmt.Errorf("unit type %q is listed twice", mapping.UnitType))
		}
		seen[mapping.UnitType] = true
		if !unitTypes[mapping.UnitType] {
			errs = append(errs, fmt.Errorf("unit type %q is not in the monster data", mapping.UnitType))
		}
		for _, spellID := range mapping.Spells {
			if GetSpellDefinition(spellID) == nil {
				errs = append(errs, fmt.Errorf("unit type %q references unknown spell %q", mapping.UnitType, spellID))
			}
		}
	}
	return errors.Join(errs...)
}

// validateCrossReferences runs once every file in this package has loaded and
// checks references from one file into another that no single-file validator
// can see.
func validateCrossReferences() error {
	var errs []error

	// Commanders start with spells that must exist
	for _, id := range GameConfig.Commander.StartingSpells {
		if GetSpellDefinition(SpellID(id)) == nil {
			errs = append(errs, fmt.Errorf("gameconfig commander.startingSpells names unknown spell %q", id))
		}
	}

	// Faction fallback positions must be on the map
	width, height := GameConfig.Display.MapWidth, GameConfig.Display.MapHeight
	for i, pos := range InitialSetupTemplate.Factions.FallbackPositions {
		if pos.X < 0 || pos.X >= width || pos.Y < 0 || pos.Y >= height {
			errs = append(errs, fmt.Errorf("initialsetup factions.fallbackPositions[%d] (%d, %d) is outside the %dx%d map",
				i, pos.X, pos.Y, width, height))
		}
	}

	return errors.Join(errs...)
}
