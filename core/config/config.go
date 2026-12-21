package config

import (
	"os"
	"path/filepath"
)

// Game configuration constants and default values

// Debug and profiling flags
const (
	// DEBUG_MODE enables debug visualization and logging
	DEBUG_MODE = true

	// ENABLE_BENCHMARKING enables pprof profiling server on localhost:6060
	ENABLE_BENCHMARKING = true

	// ENABLE_COMBAT_LOG_EXPORT enables JSON export of battle logs for post-combat analysis
	// When enabled, a JSON file is written to COMBAT_LOG_EXPORT_DIR after each battle
	ENABLE_COMBAT_LOG_EXPORT = false
	COMBAT_LOG_EXPORT_DIR    = "./combat_logs"

	// ENABLE_OVERWORLD_LOG_EXPORT enables JSON export of overworld session logs for post-game analysis
	// When enabled, a JSON file is written to OVERWORLD_LOG_EXPORT_DIR after game end (victory/defeat)
	ENABLE_OVERWORLD_LOG_EXPORT = false
	OVERWORLD_LOG_EXPORT_DIR    = "./overworld_logs"
)

// CombatConfig is the "combat" section of gameconfig.json.
type CombatConfig struct {
	DefaultMovementSpeed int     `json:"defaultMovementSpeed"`
	DefaultAttackRange   int     `json:"defaultAttackRange"`
	BaseHitChance        int     `json:"baseHitChance"`
	MaxHitRate           int     `json:"maxHitRate"`
	MaxCritChance        int     `json:"maxCritChance"`
	MaxDodgeChance       int     `json:"maxDodgeChance"`
	BaseCapacity         int     `json:"baseCapacity"`
	MaxCapacity          int     `json:"maxCapacity"`
	BaseMagicResist      int     `json:"baseMagicResist"`
	CritDamageBonus      float64 `json:"critDamageBonus"`
}

// DisplayConfig is the "display" section of gameconfig.json.
type DisplayConfig struct {
	MapWidth       int `json:"mapWidth"`
	MapHeight      int `json:"mapHeight"`
	TilePixels     int `json:"tilePixels"`
	ScaleFactor    int `json:"scaleFactor"`
	RightPadding   int `json:"rightPadding"`
	ZoomSquares    int `json:"zoomSquares"`
	StaticUIOffset int `json:"staticUIOffset"`
}

// Combat and Display are the two sections of gameconfig.json that packages
// below templates (core/common, core/coords) need. They live here, with their
// types, because those packages cannot import templates; templates.ReadGameConfig
// assigns each one whole after validating the file, and nothing else writes them.
//
// The initial values are what a package sees before the file is loaded: the
// coordinate manager built at package init, and unit tests that do not load game
// data. The game always replaces them at boot (setup/gamedata.LoadGameData).
var (
	Combat = CombatConfig{
		DefaultMovementSpeed: 3,
		DefaultAttackRange:   1,
		BaseHitChance:        80,
		MaxHitRate:           100,
		MaxCritChance:        50,
		MaxDodgeChance:       30,
		BaseCapacity:         60,
		MaxCapacity:          150,
		BaseMagicResist:      5,
		CritDamageBonus:      0.5,
	}

	Display = DisplayConfig{
		MapWidth:       100,
		MapHeight:      80,
		TilePixels:     32,
		ScaleFactor:    3,
		RightPadding:   500,
		ZoomSquares:    30,
		StaticUIOffset: 1000,
	}
)

// AssetRootRelative is the path to the assets directory, relative to the
// project root. If the folder is ever moved or renamed, change this one constant.
const AssetRootRelative = "resources/assets"

// AssetRootEnvVar, when set, overrides AssetRootRelative at runtime.
// Useful for tests, packaged builds, or running from an unusual CWD.
const AssetRootEnvVar = "TINKERROGUE_ASSET_ROOT"

// assetRoot is the resolved path to the assets directory, cached after first lookup.
var assetRoot string

// getAssetRoot returns the path to the assets directory. Resolution order:
//  1. TINKERROGUE_ASSET_ROOT env var (if set)
//  2. AssetRootRelative relative to CWD (normal case: running from project root)
//  3. "../" + AssetRootRelative (legacy: running from game_main/)
func getAssetRoot() string {
	if assetRoot != "" {
		return assetRoot
	}
	if env := os.Getenv(AssetRootEnvVar); env != "" {
		assetRoot = env
		return assetRoot
	}
	if info, err := os.Stat(AssetRootRelative); err == nil && info.IsDir() {
		assetRoot = AssetRootRelative
		return assetRoot
	}
	assetRoot = filepath.Join("..", AssetRootRelative)
	return assetRoot
}

// AssetPath builds a path relative to the assets directory.
// Works regardless of whether the binary runs from the project root or game_main/.
func AssetPath(relative string) string {
	return filepath.Join(getAssetRoot(), relative)
}

// SetAssetRoot overrides the cached asset root. Intended for tests that need
// to point AssetPath at the real resources/assets directory regardless of CWD.
// Pass "" to clear the cache and re-resolve on next call.
func SetAssetRoot(path string) {
	assetRoot = path
}

// Asset paths
var (
	PlayerImagePath = AssetPath("creatures/player1.png")
)

// Profiling configuration
const (
	ProfileServerAddr = "localhost:6060"
	CPUProfileRate    = 1000
	MemoryProfileRate = 1
)
