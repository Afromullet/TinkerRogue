package builders

import "game_main/gui/specs"

// PanelLayoutSpec defines a reusable panel configuration used by BuildTypedPanel.
type PanelLayoutSpec struct {
	Name     string      // Descriptive name for the panel
	Position PanelOption // Position on screen (TopLeft, BottomRight, ...)
	Width    float64     // Width as fraction of screen width
	Height   float64     // Height as fraction of screen height
	Padding  float64     // Padding as fraction of screen size
	Layout   PanelOption // Layout strategy (RowLayout, AnchorLayout)
}

// StandardPanels holds the named layouts that BuildTypedPanel callers reference.
// Only entries with a live caller are kept here; a lookup for a missing name
// makes BuildTypedPanel return a nil panel (see design plan bug G1).
var StandardPanels = map[string]PanelLayoutSpec{
	"message_log": {
		Name:     "Message Log",
		Position: BottomRight(),
		Width:    specs.PanelWidthNarrow,
		Height:   0.15,
		Padding:  specs.PaddingTight,
		Layout:   RowLayout(),
	},
	"player_resources": {
		Name:     "Player Resources",
		Position: TopLeft(),
		Width:    specs.PanelWidthNarrow,
		Height:   specs.PanelHeightSmall,
		Padding:  specs.PaddingTight,
		Layout:   AnchorLayout(),
	},
}
