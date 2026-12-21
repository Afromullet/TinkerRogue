package coords

import (
	"testing"

	"game_main/core/config"
)

// The map size in gameconfig.json has to reach tile indexing: the coordinate
// manager is built at package init, before the file is read, and
// ApplyDisplayConfig rebuilds it afterwards.
func TestApplyDisplayConfig_RebuildsTheCoordinateManager(t *testing.T) {
	origDisplay, origInfo, origManager := config.Display, ScreenInfo, CoordManager
	t.Cleanup(func() {
		config.Display, ScreenInfo, CoordManager = origDisplay, origInfo, origManager
	})

	config.Display.MapWidth, config.Display.MapHeight, config.Display.TilePixels = 40, 30, 16
	ApplyDisplayConfig()

	if ScreenInfo.DungeonWidth != 40 || ScreenInfo.DungeonHeight != 30 || ScreenInfo.TileSize != 16 {
		t.Errorf("ScreenInfo = %+v, want 40x30 tiles of 16px", ScreenInfo)
	}
	// Index of the first tile on the second row is the map width
	if got := CoordManager.LogicalToIndex(LogicalPosition{X: 0, Y: 1}); got != 40 {
		t.Errorf("LogicalToIndex(0,1) = %d, want 40", got)
	}
}
