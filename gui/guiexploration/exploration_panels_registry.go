package guiexploration

import (
	"fmt"

	"game_main/campaign/overworld/core"
	"game_main/core/common"
	"game_main/core/config"
	"game_main/core/coords"
	"game_main/gui/builders"
	"game_main/gui/framework"
	"game_main/gui/specs"
	"game_main/world/worldgen"
	"game_main/world/worldmapcore"

	"github.com/ebitenui/ebitenui/widget"
)

// Panel type constants for exploration mode
const (
	ExplorationPanelActionButtons framework.PanelType = "exploration_action_buttons"
	ExplorationPanelDebugMenu     framework.PanelType = "exploration_debug_menu"
)

// createExplorationSubMenu creates a vertical sub-menu panel, registers it with the controller, and returns it.
func createExplorationSubMenu(em *ExplorationMode, name string, buttons []builders.ButtonConfig) *widget.Container {
	spacing := int(float64(em.Layout.ScreenWidth) * specs.PaddingTight)
	subMenuBottomPad := int(float64(em.Layout.ScreenHeight) * (specs.BottomButtonOffset + 0.15))
	anchorLayout := builders.AnchorCenterEnd(subMenuBottomPad)

	panel := builders.CreatePanelWithConfig(builders.ContainerConfig{
		Layout: widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(spacing),
			widget.RowLayoutOpts.Padding(widget.NewInsetsSimple(10)),
		),
		LayoutData: anchorLayout,
	})
	for _, btn := range buttons {
		panel.AddChild(builders.CreateButtonWithConfig(btn))
	}
	panel.GetWidget().Visibility = widget.Visibility_Hide
	em.subMenus.Register(name, panel)
	return panel
}

// regenerateMap generates a new map using the named generator and repositions the player.
func regenerateMap(em *ExplorationMode, generatorName string) {
	// 1. Generate new map (replaces tile slice, rooms, valid positions, etc.)
	ctx := worldmapcore.GenContext{
		Width:    coords.ScreenInfo.DungeonWidth,
		Height:   coords.ScreenInfo.DungeonHeight,
		TileSize: coords.ScreenInfo.TileSize,
	}
	newMap := worldmapcore.NewGameMap(worldgen.GetGenerator(generatorName), ctx)
	*em.Context.GameMap = newMap

	// 2. Rebuild walkable grid
	core.InitWalkableGridFromPositions(
		config.Display.MapWidth,
		config.Display.MapHeight,
		em.Context.GameMap.ValidPositions(),
	)

	// 3. Reposition player
	startPos := em.Context.GameMap.StartingPosition()
	oldPos := *em.Context.PlayerData.Pos
	em.Context.PlayerData.Pos.X = startPos.X
	em.Context.PlayerData.Pos.Y = startPos.Y

	// 4. Update spatial index
	common.GlobalPositionSystem.MoveEntity(em.Context.PlayerData.PlayerEntityID, oldPos, startPos)

	// 5. Force tile re-render
	em.Context.GameMap.MarkTileColorsDirty()

	fmt.Printf("DEBUG: Regenerated map with generator '%s'\n", generatorName)
}

func init() {
	// Register debug sub-menu (map generator options)
	framework.RegisterPanel(ExplorationPanelDebugMenu, framework.PanelDescriptor{
		OnCreate: func(result *framework.PanelResult, mode framework.UIMode) error {
			em := mode.(*ExplorationMode)

			result.Container = createExplorationSubMenu(em, "debug", []builders.ButtonConfig{
				{Text: "Cavern", OnClick: func() {
					regenerateMap(em, "cavern")
					em.subMenus.CloseAll()
				}},
				{Text: "Rooms & Corridors", OnClick: func() {
					regenerateMap(em, "rooms_corridors")
					em.subMenus.CloseAll()
				}},
				{Text: "Overworld", OnClick: func() {
					regenerateMap(em, "overworld")
					em.subMenus.CloseAll()
				}},
				{Text: "Garrison Raid", OnClick: func() {
					regenerateMap(em, "garrison_raid")
					em.subMenus.CloseAll()
				}},
				{Text: "Start Raid", OnClick: func() {
					em.subMenus.CloseAll()
					em.ModeManager.RequestModeTransition(framework.ModeRaid, "Debug: Start Raid")
				}},
			})
			return nil
		},
	})

	// Register action buttons panel
	framework.RegisterPanel(ExplorationPanelActionButtons, framework.PanelDescriptor{
		OnCreate: func(result *framework.PanelResult, mode framework.UIMode) error {
			em := mode.(*ExplorationMode)

			// Detect whether squad_editor is in the current (tactical) mode manager.
			// When it is (roguelike mode), only show "Squad" and route within tactical context.
			// When it isn't (overworld mode), show both buttons as today.
			_, hasSquadInTactical := em.ModeManager.GetMode(framework.ModeSquadEditor)

			buttons := []builders.ButtonSpec{}

			// Only show Overworld button when squad_editor is NOT in tactical (i.e., overworld mode)
			if !hasSquadInTactical {
				buttons = append(buttons, builders.ButtonSpec{
					Text: "Overworld (O)", OnClick: func() {
						if em.Context.ModeCoordinator != nil {
							if err := em.Context.ModeCoordinator.ReturnToOverworld(framework.ModeOverworld); err != nil {
								fmt.Printf("ERROR: Failed to switch to overworld: %v\n", err)
							}
						}
					},
				})
			}

			// Squad button: route based on whether squad_editor is a local tactical mode
			buttons = append(buttons, builders.ButtonSpec{
				Text: "Squad", OnClick: func() {
					// Both branches are normal: the squad editor lives in whichever
					// context the game mode registered it in.
					if hasSquadInTactical {
						em.ModeManager.RequestModeTransition(framework.ModeSquadEditor, "Squad button pressed")
					} else if em.Context.ModeCoordinator != nil {
						if err := em.Context.ModeCoordinator.ReturnToOverworld(framework.ModeSquadEditor); err != nil {
							fmt.Printf("ERROR: failed to open the squad editor: %v\n", err)
						}
					}
				},
			})

			// Debug button: only show in roguelike mode (when squad_editor is in tactical context)
			if hasSquadInTactical {
				buttons = append(buttons, builders.ButtonSpec{
					Text: "Debug", OnClick: em.subMenus.Toggle("debug"),
				})
			}

			// Save button: only show in roguelike mode when save callback is available
			if hasSquadInTactical && em.Context.SaveGameCallback != nil {
				buttons = append(buttons, builders.ButtonSpec{
					Text: "Save", OnClick: func() {
						if err := em.Context.SaveGameCallback(); err != nil {
							fmt.Printf("ERROR: Failed to save game: %v\n", err)
						} else {
							fmt.Println("Game saved successfully")
						}
					},
				})
			}

			// Load button: only show in roguelike mode when load callback is available
			if hasSquadInTactical && em.Context.LoadGameCallback != nil {
				buttons = append(buttons, builders.ButtonSpec{
					Text: "Load", OnClick: func() {
						em.Context.LoadGameCallback()
					},
				})
			}

			result.Container = builders.CreateBottomActionBar(em.Layout, buttons)

			return nil
		},
	})
}
