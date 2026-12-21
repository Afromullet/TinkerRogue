package simulator

import (
	"fmt"
	"game_main/core/common"
	"game_main/setup/gamedata"
	"game_main/tactical/squads/unitdefs"

	"github.com/bytearena/ecs"
)

// bootstrapECS loads the game's static data the same way the game does
// (setup/gamedata.LoadGameData), so the simulator runs on the same unit
// templates, combat balance, perks and artifacts. No rendering dependencies.
func bootstrapECS() {
	if err := gamedata.LoadGameData(); err != nil {
		panic(fmt.Sprintf("bootstrapECS: %v", err))
	}
	fmt.Printf("Loaded %d unit templates\n", len(unitdefs.Units))
}

// newSimManager creates a fresh EntityManager with all subsystem components registered.
// Each scenario gets its own manager to avoid state leaking between battles.
func newSimManager() *common.EntityManager {
	manager := common.NewEntityManager()

	// Register core components (replicates game_main/componentinit.go:registerCoreComponents)
	common.PositionComponent = manager.World.NewComponent()
	common.NameComponent = manager.World.NewComponent()
	common.AttributeComponent = manager.World.NewComponent()
	common.PlayerComponent = manager.World.NewComponent()
	common.ResourceStockpileComponent = manager.World.NewComponent()
	common.RenderableComponent = manager.World.NewComponent()

	// Build core tags (replicates game_main/componentinit.go:buildCoreTags)
	common.AllEntitiesTag = ecs.BuildTag()

	// Initialize all registered subsystems (squads, combat, gear, etc.)
	common.InitializeSubsystems(manager)

	// Initialize position system
	common.GlobalPositionSystem = common.NewPositionSystem()

	return manager
}
