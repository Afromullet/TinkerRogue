package framework

import (
	"game_main/gui/builders"
)

// ModeConfig provides declarative configuration for mode initialization.
// This eliminates repetitive initialization code in each mode.
//
// A mode's name and its usual return mode are set once, in its constructor
// (SetModeName, SetReturnMode); the manager reads the name before Initialize runs.
//
// Usage:
//
//	func (m *MyMode) Initialize(ctx *UIContext) error {
//	    err := NewModeBuilder(&m.BaseMode, ModeConfig{StatusLabel: true}).Build(ctx)
//	    if err != nil {
//	        return err
//	    }
//
//	    // Build panels from registry
//	    return m.BuildPanels(MyPanelType1, MyPanelType2)
//	}
type ModeConfig struct {
	// ReturnMode overrides the return mode set in the constructor. Only for a
	// mode whose return mode depends on what is registered (the squad editor).
	ReturnMode ModeName

	StatusLabel bool // Whether to create a status label
}

// ModeBuilder constructs UI modes using declarative configuration.
// Eliminates repetitive initialization boilerplate across mode implementations.
type ModeBuilder struct {
	baseMode *BaseMode
	config   ModeConfig
}

// NewModeBuilder creates a builder for the given BaseMode and configuration.
// The baseMode should be embedded in your mode struct (e.g., &myMode.BaseMode).
func NewModeBuilder(baseMode *BaseMode, config ModeConfig) *ModeBuilder {
	return &ModeBuilder{
		baseMode: baseMode,
		config:   config,
	}
}

// Build initializes the mode according to the configuration.
//
// Steps performed:
// 1. Apply a return mode override, if any
// 2. Initialize BaseMode infrastructure
// 3. Register hotkeys
// 4. Create status label (if configured)
// 5. Initialize command history (if configured)
//
// After Build() completes, call BuildPanels() to add panels from the registry.
func (mb *ModeBuilder) Build(ctx *UIContext) error {
	if mb.config.ReturnMode != "" {
		mb.baseMode.SetReturnMode(mb.config.ReturnMode)
	}

	// Initialize common mode infrastructure
	mb.baseMode.InitializeBase(ctx)

	// Create status label if configured
	if mb.config.StatusLabel {
		mb.baseMode.StatusLabel = builders.CreateSmallLabel("")
		mb.baseMode.RootContainer.AddChild(mb.baseMode.StatusLabel)
	}

	return nil
}
