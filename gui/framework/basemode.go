package framework

import (
	"fmt"

	"game_main/gui/builders"
	"game_main/gui/specs"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
)

// BaseMode provides common mode infrastructure shared by all UI modes.
// Modes should embed this struct to inherit common fields and behavior.
//
// Architecture:
//   - Panels: Registry of built panels with type-safe widget access
//   - Context: Access to ECS, PlayerData, ModeCoordinator
//   - Queries: Unified ECS query service for squad/unit lookups
type BaseMode struct {
	ui            *ebitenui.UI
	Context       *UIContext              // Exported for mode access
	Layout        *specs.LayoutConfig     // Exported for mode access
	ModeManager   *UIModeManager          // Exported for mode access
	RootContainer *widget.Container       // Exported for mode access
	PanelBuilders *builders.PanelBuilders // Exported for mode access
	Queries       *GUIQueries             // Unified ECS query service - exported for mode access
	StatusLabel   *widget.Text            // Optional status label for display and logging - set by modes that need it
	Panels        *PanelRegistry          // Built panels with type-safe access

	modeName   ModeName
	returnMode ModeName         // Mode to return to on ESC/close
	self       UIMode           // Reference to concrete mode for panel building
	dialogs    []*widget.Window // Modal dialogs opened through OpenDialog that may still be open
}

// OpenDialog shows a modal dialog on this mode's UI. Open dialogs this way, not
// with GetEbitenUI().AddWindow: the mode's hotkeys and map clicks are suspended
// while a dialog opened here is up.
func (bm *BaseMode) OpenDialog(dialog *widget.Window) {
	bm.ui.AddWindow(dialog)
	bm.dialogs = append(bm.dialogs, dialog)
}

// HasOpenDialog reports whether a dialog opened with OpenDialog is still open.
func (bm *BaseMode) HasOpenDialog() bool {
	open := bm.dialogs[:0]
	for _, dialog := range bm.dialogs {
		if bm.ui.IsWindowOpen(dialog) {
			open = append(open, dialog)
		}
	}
	for i := len(open); i < len(bm.dialogs); i++ {
		bm.dialogs[i] = nil
	}
	bm.dialogs = open
	return len(bm.dialogs) > 0
}

// SetModeName sets the mode identifier
func (bm *BaseMode) SetModeName(name ModeName) {
	bm.modeName = name
}

// SetReturnMode sets the mode to return to on ESC/close
func (bm *BaseMode) SetReturnMode(name ModeName) {
	bm.returnMode = name
}

// GetReturnMode returns the mode name to return to on ESC/close
func (bm *BaseMode) GetReturnMode() ModeName {
	return bm.returnMode
}

// SetSelf stores a reference to the concrete mode for panel building.
// Call this in the concrete mode's constructor after embedding BaseMode.
func (bm *BaseMode) SetSelf(mode UIMode) {
	bm.self = mode
}

// InitializeBase sets up common mode infrastructure.
// Call this from each mode's Initialize() method before building mode-specific UI.
// Note: modeName and returnMode should be set in the mode's constructor using SetModeName and SetReturnMode.
//
// Parameters:
//   - ctx: UIContext with ECS manager, player data, etc.
func (bm *BaseMode) InitializeBase(ctx *UIContext) {
	bm.Context = ctx
	bm.Layout = specs.NewLayoutConfig(ctx.ScreenWidth, ctx.ScreenHeight)
	bm.PanelBuilders = builders.NewPanelBuilders(bm.Layout)

	// Use unified ECS query service from context
	bm.Queries = ctx.Queries

	// Initialize panel registry
	bm.Panels = NewPanelRegistry()

	// Create root ebitenui container
	bm.ui = &ebitenui.UI{}
	bm.RootContainer = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	bm.ui.Container = bm.RootContainer
}

// SetStatus updates the status label with a message.
// Modes should assign their status label to StatusLabel in Initialize() to use this.
func (bm *BaseMode) SetStatus(message string) {
	if bm.StatusLabel != nil {
		bm.StatusLabel.Label = message
	}
}

// HandleCommonInput processes standard input that's common across all modes.
// Handles ESC key to return to the designated return mode.
//
// Returns true if input was consumed (prevents further propagation).
// Modes should call this first in their HandleInput() method before processing
// mode-specific input.
func (bm *BaseMode) HandleCommonInput(inputState *InputState) bool {
	// ESC key - return to designated mode
	if inputState.ActionActive(ActionCancel) && bm.returnMode != "" {
		return bm.ModeManager.RequestModeTransition(bm.returnMode, "ESC pressed")
	}
	return false
}

// Default implementations for UIMode interface.
// Modes can override these as needed.

// GetEbitenUI returns the root ebitenui.UI for this mode.
func (bm *BaseMode) GetEbitenUI() *ebitenui.UI {
	return bm.ui
}

// GetModeName returns identifier for this mode (for debugging/logging).
func (bm *BaseMode) GetModeName() ModeName {
	return bm.modeName
}

// Update is called every frame while mode is active.
// Default implementation does nothing. Override if mode needs per-frame updates.
func (bm *BaseMode) Update(deltaTime float64) error {
	return nil
}

// Render is called to draw this mode's UI.
// Default implementation does nothing (ebitenui handles rendering automatically).
// Override if mode needs custom rendering (e.g., highlighting tiles, drawing overlays).
func (bm *BaseMode) Render(screen *ebiten.Image) {
	// No custom rendering by default - ebitenui handles everything
}

// Enter is called when switching TO this mode.
// Default implementation does nothing. Override to refresh UI state.
func (bm *BaseMode) Enter(fromMode UIMode) error {
	return nil
}

// Exit is called when switching FROM this mode to another.
// Default implementation does nothing. Override to clean up resources.
func (bm *BaseMode) Exit(toMode UIMode) error {
	return nil
}

// BuildPanels builds multiple panels from the global registry and adds them to the root container.
// Panels are built using the stored self reference (set via SetSelf) for OnCreate callbacks.
//
// Example:
//
//	cm.BuildPanels(CombatPanelTurnOrder, CombatPanelFactionInfo, CombatPanelSquadList)
func (bm *BaseMode) BuildPanels(panelTypes ...PanelType) error {
	for _, ptype := range panelTypes {
		result, err := BuildRegisteredPanel(ptype, bm.self)
		if err != nil {
			return fmt.Errorf("failed to build panel %s: %w", ptype, err)
		}
		bm.Panels.Add(result)
		if result.Container != nil {
			bm.RootContainer.AddChild(result.Container)
		}
	}
	return nil
}

// GetTextLabel returns the text label from a panel, or nil if not found.
// Use this for type-safe access to text panels.
func (bm *BaseMode) GetTextLabel(ptype PanelType) *widget.Text {
	if result := bm.Panels.Get(ptype); result != nil {
		return result.TextLabel
	}
	return nil
}

// GetPanelContainer returns the container for a panel, or nil if not found.
// Use this to add/remove children or access the panel directly.
func (bm *BaseMode) GetPanelContainer(ptype PanelType) *widget.Container {
	if result := bm.Panels.Get(ptype); result != nil {
		return result.Container
	}
	return nil
}
