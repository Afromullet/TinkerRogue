package templates

import "fmt"

// JSONInitialSetup is the root container for initial game setup configuration.
// Loaded from gamedata/initialsetup.json at startup; drives commander, squad,
// roster unit, and faction creation in setup/gamesetup.
type JSONInitialSetup struct {
	Commanders  []JSONCommanderSetup `json:"commanders"`
	RosterUnits JSONRosterUnitsSetup `json:"rosterUnits"`
	Factions    JSONFactionsSetup    `json:"factions"`
}

type JSONCommanderSetup struct {
	Name      string         `json:"name"`
	OffsetX   int            `json:"offsetX"`
	OffsetY   int            `json:"offsetY"`
	IsPrimary bool           `json:"isPrimary"`
	Squads    JSONSquadSetup `json:"squads"`
}

type JSONSquadSetup struct {
	Count      int      `json:"count"`
	NamePrefix string   `json:"namePrefix"`
	TypePool   []string `json:"typePool"`
}

type JSONRosterUnitsSetup struct {
	Count int `json:"count"`
}

type JSONFactionsSetup struct {
	StrengthMin       int                `json:"strengthMin"`
	StrengthMax       int                `json:"strengthMax"`
	FallbackPositions []JSONFactionPos   `json:"fallbackPositions"`
	Entries           []JSONFactionEntry `json:"entries"`
}

type JSONFactionPos struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type JSONFactionEntry struct {
	Type string `json:"type"`
}

// validateInitialSetup checks the file's own shape. Squad type and faction type
// names are owned by other packages (squadcore.StartingSquadRecipes and
// overworld/core.ParseFactionType); setup/gamedata checks those after the load.
func validateInitialSetup(cfg *JSONInitialSetup) error {
	if len(cfg.Commanders) == 0 {
		return fmt.Errorf("at least one commander required")
	}

	primaryCount := 0
	for i, c := range cfg.Commanders {
		if c.Name == "" {
			return fmt.Errorf("commander[%d] missing name", i)
		}
		if c.Squads.Count < 0 {
			return fmt.Errorf("commander[%d] squads.count must be >= 0", i)
		}
		if c.Squads.Count > 0 && len(c.Squads.TypePool) == 0 {
			return fmt.Errorf("commander[%d] squads.typePool empty but count > 0", i)
		}
		if c.IsPrimary {
			primaryCount++
			if c.OffsetX != 0 || c.OffsetY != 0 {
				return fmt.Errorf("primary commander %q must have offset (0,0)", c.Name)
			}
		}
	}
	if primaryCount != 1 {
		return fmt.Errorf("exactly one commander must be marked isPrimary (found %d)", primaryCount)
	}

	if cfg.RosterUnits.Count < 0 {
		return fmt.Errorf("rosterUnits.count must be >= 0")
	}

	f := cfg.Factions
	if f.StrengthMin < 1 {
		return fmt.Errorf("factions.strengthMin must be >= 1")
	}
	if f.StrengthMax < f.StrengthMin {
		return fmt.Errorf("factions.strengthMax must be >= strengthMin")
	}
	if len(f.FallbackPositions) < len(f.Entries) {
		return fmt.Errorf("fallbackPositions (%d) must have at least one entry per faction (%d)",
			len(f.FallbackPositions), len(f.Entries))
	}
	for i, e := range f.Entries {
		if e.Type == "" {
			return fmt.Errorf("factions.entries[%d] has no type", i)
		}
	}
	return nil
}
