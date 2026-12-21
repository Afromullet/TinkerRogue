package gamedata

import (
	"errors"
	"fmt"
	"sort"

	"game_main/campaign/overworld/core"
	"game_main/tactical/powers/effects"
	"game_main/tactical/powers/perks"
	"game_main/tactical/powers/spells"
	"game_main/tactical/squads/squadcore"
	"game_main/templates"
)

// validateOwnedNames checks the names in the loaded data whose meaning is
// owned by a package above templates: stat names (effects), area shapes
// (spells), perk IDs (perks), squad types (squadcore) and faction types
// (overworld/core). Each check asks the owner, so no list of valid names is
// repeated here or in templates.
func validateOwnedNames() error {
	var errs []error

	// Stat names in spell and artifact modifiers
	for _, id := range sortedKeys(templates.SpellRegistry) {
		for _, mod := range templates.SpellRegistry[id].StatModifiers {
			if _, err := effects.ParseStatType(mod.Stat); err != nil {
				errs = append(errs, fmt.Errorf("spell %q: %w", id, err))
			}
		}
	}
	for _, id := range sortedKeys(templates.ArtifactRegistry) {
		for _, mod := range templates.ArtifactRegistry[id].StatModifiers {
			if _, err := effects.ParseStatType(mod.Stat); err != nil {
				errs = append(errs, fmt.Errorf("artifact %q: %w", id, err))
			}
		}
	}

	// Area spell shapes
	for _, id := range sortedKeys(templates.SpellRegistry) {
		spell := templates.SpellRegistry[id]
		if !spell.IsAoE() {
			continue
		}
		if err := spells.ValidateShape(spell.Shape); err != nil {
			errs = append(errs, fmt.Errorf("spell %q: %w", id, err))
		}
	}

	// Perks every commander starts with
	for _, id := range templates.GameConfig.Commander.StartingPerks {
		if perks.PerkRegistry[perks.PerkID(id)] == nil {
			errs = append(errs, fmt.Errorf("gameconfig commander.startingPerks names unknown perk %q", id))
		}
	}

	// Starting squad types and faction types
	for i, commander := range templates.InitialSetupTemplate.Commanders {
		for _, squadType := range commander.Squads.TypePool {
			if _, ok := squadcore.StartingSquadRecipes[squadType]; !ok {
				errs = append(errs, fmt.Errorf("initialsetup commanders[%d] squads.typePool names unknown squad type %q (known: %v)",
					i, squadType, squadcore.StartingSquadTypeIDs()))
			}
		}
	}
	for i, entry := range templates.InitialSetupTemplate.Factions.Entries {
		if _, ok := core.ParseFactionType(entry.Type); !ok {
			errs = append(errs, fmt.Errorf("initialsetup factions.entries[%d] names unknown faction type %q", i, entry.Type))
		}
	}

	return errors.Join(errs...)
}

// sortedKeys returns a map's keys in order, so validation reports are stable.
func sortedKeys[K ~string, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}
