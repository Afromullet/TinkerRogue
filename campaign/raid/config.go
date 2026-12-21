package raid

import (
	"errors"
	"fmt"
	"log"

	"game_main/core/coords"
	"game_main/templates"
)

// RaidConfig holds the loaded raid configuration. Set by LoadRaidConfig, which
// setup/gamedata.LoadGameData runs at boot. Every value in it has been
// validated, so readers use it directly; there are no code defaults behind it.
var RaidConfig *RaidConfiguration

// RaidConfiguration mirrors the raidconfig.json structure.
type RaidConfiguration struct {
	Raid                RaidSettings                `json:"raid"`
	Recovery            RecoverySettings            `json:"recovery"`
	Alert               AlertSettings               `json:"alert"`
	Rewards             RewardSettings              `json:"rewards"`
	ArchetypeAssignment ArchetypeAssignmentSettings `json:"archetypeAssignment"`
}

type RaidSettings struct {
	MaxPlayerSquads         int `json:"maxPlayerSquads"`
	MaxDeployedPerEncounter int `json:"maxDeployedPerEncounter"`
	DefaultFloorCount       int `json:"defaultFloorCount"`
	ReservesPerFloor        int `json:"reservesPerFloor"`
	ExtraReservesAfterFloor int `json:"extraReservesAfterFloor"`
	CombatPositionX         int `json:"combatPositionX"`
	CombatPositionY         int `json:"combatPositionY"`
}

type RecoverySettings struct {
	DeployedHPPercent int `json:"deployedHPPercent"`
	ReserveHPPercent  int `json:"reserveHPPercent"`
	RestRoomHPPercent int `json:"restRoomHPPercent"`
}

type AlertSettings struct {
	Levels []AlertLevelConfig `json:"levels"`
}

type AlertLevelConfig struct {
	Level              int    `json:"level"`
	Name               string `json:"name"`
	EncounterThreshold int    `json:"encounterThreshold"`
	ActivatesReserves  bool   `json:"activatesReserves"`
}

type RewardSettings struct {
	CommandPostManaRestore int `json:"commandPostManaRestore"`
	BaseGoldPerRoom        int `json:"baseGoldPerRoom"`
	BaseXPPerRoom          int `json:"baseXPPerRoom"`
	BaseArcanaPerRoom      int `json:"baseArcanaPerRoom"`
	BaseSkillPerRoom       int `json:"baseSkillPerRoom"`
	FloorScalePercent      int `json:"floorScalePercent"`
}

type ArchetypeAssignmentSettings struct {
	CriticalPathArchetypes []string `json:"criticalPathArchetypes"`
	BranchArchetypes       []string `json:"branchArchetypes"`
	EliteArchetypes        []string `json:"eliteArchetypes"`
	EliteFloorThreshold    int      `json:"eliteFloorThreshold"`
	ReserveArchetypes      []string `json:"reserveArchetypes"`
}

var raidConfigLoader = templates.Loader[RaidConfiguration]{
	Name:     "raidconfig",
	Path:     templates.RaidConfigPath,
	Validate: validateRaidConfig,
}

// LoadRaidConfig reads and validates raidconfig.json into RaidConfig.
func LoadRaidConfig() error {
	cfg, err := raidConfigLoader.Load()
	if err != nil {
		return err
	}
	RaidConfig = &cfg
	log.Printf("[raid] raid config loaded: %d alert levels", len(cfg.Alert.Levels))
	return nil
}

func validateRaidConfig(cfg *RaidConfiguration) error {
	var errs []error
	positive := func(name string, value int) {
		if value <= 0 {
			errs = append(errs, fmt.Errorf("%s must be positive, got %d", name, value))
		}
	}
	notNegative := func(name string, value int) {
		if value < 0 {
			errs = append(errs, fmt.Errorf("%s must not be negative, got %d", name, value))
		}
	}
	percent := func(name string, value int) {
		if value < 0 || value > 100 {
			errs = append(errs, fmt.Errorf("%s must be between 0 and 100, got %d", name, value))
		}
	}
	notEmpty := func(name string, list []string) {
		if len(list) == 0 {
			errs = append(errs, fmt.Errorf("%s must not be empty", name))
		}
	}

	positive("raid.maxPlayerSquads", cfg.Raid.MaxPlayerSquads)
	positive("raid.maxDeployedPerEncounter", cfg.Raid.MaxDeployedPerEncounter)
	if cfg.Raid.MaxDeployedPerEncounter > cfg.Raid.MaxPlayerSquads {
		errs = append(errs, fmt.Errorf("raid.maxDeployedPerEncounter (%d) is more than raid.maxPlayerSquads (%d)",
			cfg.Raid.MaxDeployedPerEncounter, cfg.Raid.MaxPlayerSquads))
	}
	positive("raid.defaultFloorCount", cfg.Raid.DefaultFloorCount)
	positive("raid.reservesPerFloor", cfg.Raid.ReservesPerFloor)
	positive("raid.extraReservesAfterFloor", cfg.Raid.ExtraReservesAfterFloor)
	notNegative("raid.combatPositionX", cfg.Raid.CombatPositionX)
	notNegative("raid.combatPositionY", cfg.Raid.CombatPositionY)

	percent("recovery.deployedHPPercent", cfg.Recovery.DeployedHPPercent)
	percent("recovery.reserveHPPercent", cfg.Recovery.ReserveHPPercent)
	percent("recovery.restRoomHPPercent", cfg.Recovery.RestRoomHPPercent)

	// Alert levels are numbered from 0 with no gaps, and each needs at least as
	// many encounters as the one before
	if len(cfg.Alert.Levels) == 0 {
		errs = append(errs, errors.New("alert.levels must not be empty"))
	}
	for i, lvl := range cfg.Alert.Levels {
		if lvl.Level != i {
			errs = append(errs, fmt.Errorf("alert.levels[%d] has level %d, want %d", i, lvl.Level, i))
		}
		if lvl.Name == "" {
			errs = append(errs, fmt.Errorf("alert.levels[%d] has no name", i))
		}
		if i == 0 && lvl.EncounterThreshold != 0 {
			errs = append(errs, fmt.Errorf("alert.levels[0].encounterThreshold must be 0, got %d", lvl.EncounterThreshold))
		}
		if i > 0 && lvl.EncounterThreshold < cfg.Alert.Levels[i-1].EncounterThreshold {
			errs = append(errs, fmt.Errorf("alert.levels[%d].encounterThreshold is lower than the level before it", i))
		}
	}

	notNegative("rewards.commandPostManaRestore", cfg.Rewards.CommandPostManaRestore)
	notNegative("rewards.baseGoldPerRoom", cfg.Rewards.BaseGoldPerRoom)
	notNegative("rewards.baseXPPerRoom", cfg.Rewards.BaseXPPerRoom)
	positive("rewards.baseArcanaPerRoom", cfg.Rewards.BaseArcanaPerRoom)
	positive("rewards.baseSkillPerRoom", cfg.Rewards.BaseSkillPerRoom)
	notNegative("rewards.floorScalePercent", cfg.Rewards.FloorScalePercent)

	notEmpty("archetypeAssignment.criticalPathArchetypes", cfg.ArchetypeAssignment.CriticalPathArchetypes)
	notEmpty("archetypeAssignment.branchArchetypes", cfg.ArchetypeAssignment.BranchArchetypes)
	notEmpty("archetypeAssignment.eliteArchetypes", cfg.ArchetypeAssignment.EliteArchetypes)
	notEmpty("archetypeAssignment.reserveArchetypes", cfg.ArchetypeAssignment.ReserveArchetypes)
	positive("archetypeAssignment.eliteFloorThreshold", cfg.ArchetypeAssignment.EliteFloorThreshold)

	return errors.Join(errs...)
}

// GetAlertLevel returns the alert config for a given level. Returns nil if not found.
func GetAlertLevel(level int) *AlertLevelConfig {
	for i := range RaidConfig.Alert.Levels {
		if RaidConfig.Alert.Levels[i].Level == level {
			return &RaidConfig.Alert.Levels[i]
		}
	}
	return nil
}

// DefaultFloorCount returns the configured number of floors in a raid.
func DefaultFloorCount() int {
	return RaidConfig.Raid.DefaultFloorCount
}

// MaxPlayerSquads returns the configured number of squads the player takes on a raid.
func MaxPlayerSquads() int {
	return RaidConfig.Raid.MaxPlayerSquads
}

// MaxDeployedPerEncounter returns the configured number of squads deployed per encounter.
func MaxDeployedPerEncounter() int {
	return RaidConfig.Raid.MaxDeployedPerEncounter
}

// CombatPosition returns the configured map position where raid combat takes place.
func CombatPosition() coords.LogicalPosition {
	return coords.LogicalPosition{X: RaidConfig.Raid.CombatPositionX, Y: RaidConfig.Raid.CombatPositionY}
}

// ReserveCountForFloor returns the number of reserve squads for a given floor
// number: the configured base, plus one from the configured floor onward.
func ReserveCountForFloor(floorNumber int) int {
	count := RaidConfig.Raid.ReservesPerFloor
	if floorNumber >= RaidConfig.Raid.ExtraReservesAfterFloor {
		count++
	}
	return count
}

// CriticalPathArchetypes returns the configured critical path archetype list.
func CriticalPathArchetypes() []string {
	return RaidConfig.ArchetypeAssignment.CriticalPathArchetypes
}

// BranchArchetypes returns the configured branch archetype list.
func BranchArchetypes() []string {
	return RaidConfig.ArchetypeAssignment.BranchArchetypes
}

// EliteArchetypes returns the configured elite archetype list.
func EliteArchetypes() []string {
	return RaidConfig.ArchetypeAssignment.EliteArchetypes
}

// EliteFloorThreshold returns the floor number at which elite archetypes unlock.
func EliteFloorThreshold() int {
	return RaidConfig.ArchetypeAssignment.EliteFloorThreshold
}

// ReserveArchetypes returns the configured reserve archetype list.
func ReserveArchetypes() []string {
	return RaidConfig.ArchetypeAssignment.ReserveArchetypes
}
