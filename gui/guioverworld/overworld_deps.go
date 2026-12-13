package guioverworld

import (
	"game_main/core/common"
	"game_main/gui/framework"
	"game_main/mind/combatlifecycle"
	"game_main/tactical/commander"
)

// OverworldModeDeps consolidates shared dependencies for overworld handlers.
// Pattern from gui/guicombat/combatbase/deps.go.
type OverworldModeDeps struct {
	State             *framework.OverworldState
	Manager           *common.EntityManager
	PlayerData        *common.PlayerData
	Queries           *framework.GUIQueries
	Renderer          *OverworldRenderer
	ModeManager       *framework.UIModeManager
	ModeCoordinator   *framework.GameModeCoordinator
	CommanderMovement *commander.CommanderMovementSystem
	StartCombat       func(starter combatlifecycle.CombatStarter) error
	LogEvent          func(string) // callback to append to event log
	RefreshPanels     func()       // callback to trigger panel refresh
}
