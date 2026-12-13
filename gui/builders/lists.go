package builders

import "github.com/ebitenui/ebitenui/widget"

// ============================================
// SIMPLE STRING LIST HELPERS
// ============================================

// SimpleStringListConfig provides configuration for simple string lists
type SimpleStringListConfig struct {
	Entries       []string
	OnSelect      func(selected string)
	ScreenWidth   int
	ScreenHeight  int
	WidthPercent  float64 // Default 0.3
	HeightPercent float64 // Default 0.3
	LayoutData    interface{}
}

// CreateSimpleStringList creates a list widget for selecting from string entries
func CreateSimpleStringList(config SimpleStringListConfig) *widget.List {
	// Apply defaults
	if config.WidthPercent == 0 {
		config.WidthPercent = 0.3
	}
	if config.HeightPercent == 0 {
		config.HeightPercent = 0.3
	}

	// Calculate dimensions
	listWidth := int(float64(config.ScreenWidth) * config.WidthPercent)
	listHeight := int(float64(config.ScreenHeight) * config.HeightPercent)

	// Convert strings to interface{} slice
	entries := make([]interface{}, len(config.Entries))
	for i, s := range config.Entries {
		entries[i] = s
	}

	listConfig := ListConfig{
		Entries:   entries,
		MinWidth:  listWidth,
		MinHeight: listHeight,
		EntryLabelFunc: func(e interface{}) string {
			return e.(string)
		},
		LayoutData: config.LayoutData,
	}

	if config.OnSelect != nil {
		listConfig.OnEntrySelected = func(e interface{}) {
			config.OnSelect(e.(string))
		}
	}

	return CreateListWithConfig(listConfig)
}
