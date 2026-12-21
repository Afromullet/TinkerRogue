package templates

import "game_main/core/config"

// JSONGameConfig is the root container for game balance configuration.
// Loaded from gamedata/gameconfig.json at startup.
type JSONGameConfig struct {
	Player    PlayerConfig             `json:"player"`
	Commander CommanderConfig          `json:"commander"`
	FactionAI FactionStartingResources `json:"factionAI"`
	Combat    config.CombatConfig      `json:"combat"`  // owned by core/config
	Display   config.DisplayConfig     `json:"display"` // owned by core/config
	Encounter EncounterRewardsConfig   `json:"encounter"`
}

type PlayerConfig struct {
	Attributes PlayerAttributesConfig `json:"attributes"`
	Resources  PlayerResourcesConfig  `json:"resources"`
	Limits     PlayerLimitsConfig     `json:"limits"`
}

type PlayerAttributesConfig struct {
	Strength   int `json:"strength"`
	Dexterity  int `json:"dexterity"`
	Magic      int `json:"magic"`
	Leadership int `json:"leadership"`
	Armor      int `json:"armor"`
	Weapon     int `json:"weapon"`
}

type PlayerResourcesConfig struct {
	Gold  int `json:"gold"`
	Iron  int `json:"iron"`
	Wood  int `json:"wood"`
	Stone int `json:"stone"`
}

type PlayerLimitsConfig struct {
	MaxUnits                 int `json:"maxUnits"`
	MaxArtifacts             int `json:"maxArtifacts"`
	MaxArtifactsPerCommander int `json:"maxArtifactsPerCommander"`
}

type CommanderConfig struct {
	MovementSpeed  int      `json:"movementSpeed"`
	MaxCommanders  int      `json:"maxCommanders"`
	Cost           int      `json:"cost"`
	MaxSquads      int      `json:"maxSquads"`
	StartingMana   int      `json:"startingMana"`
	MaxMana        int      `json:"maxMana"`
	StartingPerks  []string `json:"startingPerks"`
	StartingSpells []string `json:"startingSpells"`
}

// FactionStartingResources defines the per-faction starting stockpile populated
// from gameconfig.json's "factionAI" key. Distinct from FactionAIConfig in
// schema_overworld.go, which holds faction tactical AI tunables.
type FactionStartingResources struct {
	StartingGold  int `json:"startingGold"`
	StartingIron  int `json:"startingIron"`
	StartingWood  int `json:"startingWood"`
	StartingStone int `json:"startingStone"`
}

// EncounterRewardsConfig holds the tunables for overworld threat-encounter reward
// scaling. Consumed by mind/encounter.CalculateIntensityReward.
//
// Formula: reward = (Base + PerIntensity * intensity) * (1.0 + MultiplierStep * intensity)
type EncounterRewardsConfig struct {
	BaseGold                int     `json:"baseGold"`
	GoldPerIntensity        int     `json:"goldPerIntensity"`
	BaseXP                  int     `json:"baseXP"`
	XPPerIntensity          int     `json:"xpPerIntensity"`
	BasePoints              int     `json:"basePoints"`
	PointsPerIntensity      int     `json:"pointsPerIntensity"`
	IntensityMultiplierStep float64 `json:"intensityMultiplierStep"`
}
