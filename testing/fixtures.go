package testing

import (
	"path/filepath"
	"runtime"

	"game_main/core/common"
	"game_main/core/config"
)

// ========================================
// EntityManager Fixtures
// ========================================

// NewTestEntityManager creates a fully initialized EntityManager for testing.
// This is the single source of truth for test setup, replacing the duplicated
// setupTestManager functions across multiple test files.
//
// Initializes:
// - Common components (Position, Attribute, Name, Player, PlayerResources)
// - PositionSystem (fresh instance for isolation)
// - Squad system (components and tags) via InitializeSquadData
// - Other ECS components as needed
//
// This is a lightweight, generic fixture that works for all test scenarios.
// For specialized test setups (e.g., combat system initialization),
// call additional initialization functions as needed in your tests.
func NewTestEntityManager() *common.EntityManager {
	manager := common.NewEntityManager()

	// Initialize common components
	common.PositionComponent = manager.World.NewComponent()
	common.AttributeComponent = manager.World.NewComponent()
	common.NameComponent = manager.World.NewComponent()
	common.PlayerComponent = manager.World.NewComponent()
	common.ResourceStockpileComponent = manager.World.NewComponent()
	common.RenderableComponent = manager.World.NewComponent()

	// Initialize PositionSystem (fresh instance for each test)
	common.GlobalPositionSystem = common.NewPositionSystem()

	// Initialize all registered subsystems (squads, combat, gear, etc.)
	common.InitializeSubsystems(manager)

	return manager
}

// ========================================
// Game data
// ========================================

// UseRealAssets points config.AssetPath at the repository's resources/assets
// directory, wherever the test binary runs from (go test sets the working
// directory to the package under test). Call it from TestMain before loading any
// gamedata file.
func UseRealAssets() {
	_, thisFile, _, _ := runtime.Caller(0)
	// thisFile = <repo>/testing/fixtures.go
	repoRoot := filepath.Dir(filepath.Dir(thisFile))
	config.SetAssetRoot(filepath.Join(repoRoot, "resources", "assets"))
}
