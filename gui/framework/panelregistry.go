package framework

import (
	"fmt"

	"github.com/ebitenui/ebitenui/widget"
)

// PanelType identifies a type of panel in the registry.
// Each mode package defines its own PanelType constants.
type PanelType string

// PanelDescriptor defines how to build a panel. OnCreate builds the container
// and its widgets and records them on the PanelResult.
type PanelDescriptor struct {
	OnCreate func(*PanelResult, UIMode) error
}

// PanelResult holds the built panel and its widgets
type PanelResult struct {
	// Container is the root panel container
	Container *widget.Container

	// Type identifies this panel
	Type PanelType

	// TextLabel is the panel's primary text widget, when it has one
	TextLabel *widget.Text

	// Custom widgets, keyed by name
	Custom map[string]interface{}
}

// Global panel registry
var panelRegistry = make(map[PanelType]PanelDescriptor)

// RegisterPanel adds a panel type to the global registry.
// Call this in init() functions to define panel types.
func RegisterPanel(ptype PanelType, desc PanelDescriptor) {
	panelRegistry[ptype] = desc
}

// BuildRegisteredPanel creates a panel from the registry.
// Returns a PanelResult with the container and widget references.
func BuildRegisteredPanel(ptype PanelType, mode UIMode) (*PanelResult, error) {
	desc, ok := panelRegistry[ptype]
	if !ok {
		return nil, fmt.Errorf("unknown panel type: %s", ptype)
	}
	if desc.OnCreate == nil {
		return nil, fmt.Errorf("panel %s has no OnCreate", ptype)
	}

	result := &PanelResult{
		Type:   ptype,
		Custom: make(map[string]interface{}),
	}
	if err := desc.OnCreate(result, mode); err != nil {
		return nil, fmt.Errorf("panel %s OnCreate failed: %w", ptype, err)
	}
	return result, nil
}

// PanelRegistry manages built panels for a mode
type PanelRegistry struct {
	panels map[PanelType]*PanelResult
}

// NewPanelRegistry creates an empty panel registry
func NewPanelRegistry() *PanelRegistry {
	return &PanelRegistry{
		panels: make(map[PanelType]*PanelResult),
	}
}

// Add stores a built panel
func (pr *PanelRegistry) Add(result *PanelResult) {
	pr.panels[result.Type] = result
}

// Get retrieves a built panel by type
func (pr *PanelRegistry) Get(ptype PanelType) *PanelResult {
	return pr.panels[ptype]
}

// GetPanelWidget retrieves a typed widget from a panel's Custom map.
// Returns the zero value of T if the panel or key doesn't exist.
func GetPanelWidget[T any](pr *PanelRegistry, panelType PanelType, key string) T {
	var zero T
	result := pr.Get(panelType)
	if result == nil {
		return zero
	}
	if val, ok := result.Custom[key].(T); ok {
		return val
	}
	return zero
}
