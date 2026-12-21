package perks

import (
	"errors"
	"fmt"
	"log"
	"slices"

	"game_main/templates"
)

// PerkTier classifies perk implementation complexity.
type PerkTier int

const (
	PerkTierConditioning   PerkTier = iota // Tier 1: Simple conditionals
	PerkTierSpecialization                 // Tier 2: Event reactions, targeting, state tracking
)

func (t PerkTier) String() string {
	switch t {
	case PerkTierConditioning:
		return "Combat Conditioning"
	case PerkTierSpecialization:
		return "Combat Specialization"
	default:
		return "Unknown"
	}
}

// PerkCategory classifies the tactical purpose of a perk.
type PerkCategory int

const (
	CategoryOffense  PerkCategory = iota // Damage-oriented perks
	CategoryDefense                      // Damage reduction, cover perks
	CategoryTactical                     // Targeting, positioning perks
	CategoryReactive                     // Event-triggered perks
	CategoryDoctrine                     // Squad-wide behavioral changes
)

func (c PerkCategory) String() string {
	switch c {
	case CategoryOffense:
		return "Offense"
	case CategoryDefense:
		return "Defense"
	case CategoryTactical:
		return "Tactical"
	case CategoryReactive:
		return "Reactive"
	case CategoryDoctrine:
		return "Doctrine"
	default:
		return "Unknown"
	}
}

// PerkDefinition is a static blueprint loaded from JSON.
// The perk's ID is used as the key into the hook registry.
type PerkDefinition struct {
	ID            PerkID       `json:"id"`
	Name          string       `json:"name"`
	Description   string       `json:"description"`
	Tier          PerkTier     `json:"tier"`
	Category      PerkCategory `json:"category"`
	ExclusiveWith []PerkID     `json:"exclusiveWith"` // Mutually exclusive perk IDs
	UnlockCost    int          `json:"unlockCost"`    // Perk points to unlock
}

// PerkRegistry is the global registry of all perk definitions, keyed by perk ID.
var PerkRegistry = make(map[PerkID]*PerkDefinition)

// GetPerkDefinition looks up a perk by ID. Returns nil if not found.
func GetPerkDefinition(id PerkID) *PerkDefinition {
	return PerkRegistry[id]
}

// GetAllPerkIDs returns all perk IDs from the registry.
func GetAllPerkIDs() []PerkID {
	ids := make([]PerkID, 0, len(PerkRegistry))
	for id := range PerkRegistry {
		ids = append(ids, id)
	}
	// Sorted, so that lists built from it keep their order between refreshes.
	slices.Sort(ids)
	return ids
}

// perkDataFile is the JSON wrapper for perk definitions.
type perkDataFile struct {
	Perks []PerkDefinition `json:"perks"`
}

var perkDataLoader = templates.Loader[perkDataFile]{
	Name:     "perks",
	Path:     templates.PerkDataPath,
	Validate: validatePerkData,
}

// LoadPerkDefinitions reads perkdata.json and replaces PerkRegistry with its
// contents. Any problem in the file (missing ID or name, duplicate ID, an
// exclusiveWith entry that does not exist or is not mutual) is an error and
// leaves the registry as it was.
func LoadPerkDefinitions() error {
	file, err := perkDataLoader.Load()
	if err != nil {
		return err
	}
	registry := make(map[PerkID]*PerkDefinition, len(file.Perks))
	for i := range file.Perks {
		registry[file.Perks[i].ID] = &file.Perks[i]
	}
	PerkRegistry = registry
	log.Printf("[perks] perk definitions loaded: %d", len(PerkRegistry))
	return nil
}

func validatePerkData(file *perkDataFile) error {
	var errs []error
	byID := make(map[PerkID]*PerkDefinition, len(file.Perks))
	for i := range file.Perks {
		perk := &file.Perks[i]
		if perk.ID == "" {
			errs = append(errs, fmt.Errorf("perk #%d has no id", i))
			continue
		}
		if perk.Name == "" {
			errs = append(errs, fmt.Errorf("perk %q has no name", perk.ID))
		}
		if _, exists := byID[perk.ID]; exists {
			errs = append(errs, fmt.Errorf("duplicate perk ID %q", perk.ID))
			continue
		}
		byID[perk.ID] = perk
	}

	// Exclusive pairs must exist and be declared on both sides
	for i := range file.Perks {
		perk := &file.Perks[i]
		for _, exID := range perk.ExclusiveWith {
			other := byID[exID]
			if other == nil {
				errs = append(errs, fmt.Errorf("perk %q has exclusiveWith %q which doesn't exist", perk.ID, exID))
				continue
			}
			mutual := false
			for _, otherExID := range other.ExclusiveWith {
				if otherExID == perk.ID {
					mutual = true
					break
				}
			}
			if !mutual {
				errs = append(errs, fmt.Errorf("perk %q is exclusive with %q but not vice versa", perk.ID, exID))
			}
		}
	}
	return errors.Join(errs...)
}

// ValidateHookCoverage checks that JSON definitions and behavior registrations
// are in sync: every perk in the data has code behind it and the reverse.
// Returns nil when they match.
func ValidateHookCoverage() error {
	var errs []error
	for id := range PerkRegistry {
		if GetPerkBehavior(id) == nil {
			errs = append(errs, fmt.Errorf("perk %q has a JSON definition but no registered behavior", id))
		}
	}
	for id := range perkBehaviorImpls {
		if PerkRegistry[id] == nil {
			errs = append(errs, fmt.Errorf("perk %q has a registered behavior but no JSON definition", id))
		}
	}
	return errors.Join(errs...)
}
