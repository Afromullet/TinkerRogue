package guiexploration

import (
	"game_main/gui/framework"
)

// ExplorationMode is the default UI mode during dungeon exploration
type ExplorationMode struct {
	framework.BaseMode // Embed common mode infrastructure

	// Sub-menu controller (manages debug sub-menu visibility)
	subMenus *framework.SubMenuController

	// Input action map (includes camera bindings for exploration)
	actionMap *framework.ActionMap
}

func NewExplorationMode(modeManager *framework.UIModeManager) *ExplorationMode {
	mode := &ExplorationMode{}
	mode.SetModeName("exploration")
	mode.SetReturnMode("") // No return mode - exploration is the main mode
	mode.ModeManager = modeManager
	mode.SetSelf(mode) // Required for panel registry building
	return mode
}

// GetActionMap implements framework.ActionMapProvider.
func (em *ExplorationMode) GetActionMap() *framework.ActionMap {
	return em.actionMap
}

func (em *ExplorationMode) Initialize(ctx *framework.UIContext) error {
	// Build base UI using ModeBuilder (minimal config - panels handled by registry)
	err := framework.NewModeBuilder(&em.BaseMode, framework.ModeConfig{
		ModeName:   "exploration",
		ReturnMode: "", // No return mode - exploration is the main mode

	}).Build(ctx)

	if err != nil {
		return err
	}

	// Initialize action map: merge camera bindings for exploration mode
	em.actionMap = framework.DefaultCameraBindings()

	// Initialize sub-menu controller before building panels (panels register with it).
	// Pass RootContainer so hidden sub-menus are removed from the widget tree rather
	// than only visibility-toggled — otherwise their ScrollContainers create stale
	// BlockLower input layers that swallow clicks on overlapping visible panels.
	em.subMenus = framework.NewSubMenuController(em.RootContainer)

	// Build panels from registry (debug menu must be built before action buttons)
	return em.BuildPanels(
		ExplorationPanelDebugMenu,
		ExplorationPanelActionButtons,
	)
}

func (em *ExplorationMode) HandleInput(inputState *framework.InputState) bool {
	// Handle common input first (ESC key, registered hotkeys)
	return em.HandleCommonInput(inputState)
}
