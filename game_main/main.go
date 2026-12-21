// Package main implements the core game loop and initialization for the roguelike game.
// It uses the Ebiten 2D game engine and manages the ECS (Entity Component System),
// input handling, rendering, and overall game state coordination.
//
// Setup: Run `go mod tidy` to install dependencies
// Build: Run `go build -o game_main/game_main.exe game_main/*.go`
// Run: Execute `go run game_main/*.go`
package main

import (
	"flag"
	"fmt"
	"game_main/campaign/overworld/core"
	"game_main/core/common"
	"game_main/core/config"
	"game_main/core/coords"
	"game_main/gui/framework"
	"game_main/gui/guistartmenu"
	"game_main/input"
	"game_main/setup/gamesetup"
	"game_main/visual/maprender"
	"game_main/visual/rendering"
	"game_main/visual/vfx"
	"game_main/world/worldmapcore"
	"log"
	"math"

	_ "image/png" // Required for PNG image loading

	_ "game_main/setup/savesystem/chunks" // Blank import to register SaveChunks via init()
	_ "game_main/world/worldgen"          // Register worldgen generators via init()

	"github.com/hajimehoshi/ebiten/v2"
)

// Game holds all game state and systems.
// It is the main struct passed to the Ebiten game engine.
type Game struct {
	em                  common.EntityManager
	gameModeCoordinator *framework.GameModeCoordinator // Coordinates Overworld and Tactical UI contexts
	playerData          common.PlayerData
	gameMap             worldmapcore.GameMap
	cameraController    *input.CameraController
	renderingCache      *rendering.RenderingCache // Cached view for rendering hot path (3-5x faster)
	startMenu           *guistartmenu.StartMenu
	showStartMenu       bool
	pendingLoad         bool
}

// NewGame creates and initializes a new Game instance.
// All initialization logic is delegated to the setup package.
func NewGame() (*Game, error) {
	g := &Game{}
	if err := SetupSharedSystems(g); err != nil {
		return nil, err
	}
	return g, nil
}

// HandleInput processes all player input and updates game state.
// It handles movement, combat, UI interactions through the InputCoordinator,
// updates player stats, processes status effects, and cleans up dead entities.
func HandleInput(g *Game) {
	// Handle camera input using the tactical manager's InputState
	inputState := g.gameModeCoordinator.GetTacticalManager().GetInputState()
	g.cameraController.HandleInput(inputState)
}

// Update is called each frame by the Ebiten engine.
// It processes UI updates, visual effects, debug input, and main game logic.
func (g *Game) Update() error {
	if g.showStartMenu {
		g.startMenu.Update()
		switch g.startMenu.GetSelection() {
		// A game that cannot be set up ends the program: the returned error
		// reaches main, the one place that exits.
		case guistartmenu.ModeOverworld:
			if err := SetupOverworldMode(g); err != nil {
				return err
			}
			g.showStartMenu = false
		case guistartmenu.ModeRoguelike:
			if err := SetupRoguelikeMode(g); err != nil {
				return err
			}
			g.showStartMenu = false
		case guistartmenu.ModeLoadRoguelike:
			if err := SetupRoguelikeFromSave(g); err != nil {
				log.Printf("Failed to load save: %v, starting fresh", err)
				if err := SetupRoguelikeMode(g); err != nil {
					return err
				}
			}
			g.showStartMenu = false
		}
		return nil
	}

	if g.pendingLoad {
		g.pendingLoad = false
		if err := SetupRoguelikeFromSave(g); err != nil {
			log.Printf("Failed to load save: %v, continuing current game", err)
		}
		return nil
	}

	// Update game mode coordinator (handles input and UI state for active context)
	deltaTime := 1.0 / 60.0 // 60 FPS
	if err := g.gameModeCoordinator.Update(deltaTime); err != nil {
		return err
	}

	vfx.VXHandler.UpdateVisualEffects()

	HandleInput(g)

	return nil
}

// Draw renders the game to the screen buffer.
// It handles map rendering, entity rendering, UI drawing, and visual effects.
func (g *Game) Draw(screen *ebiten.Image) {
	if g.showStartMenu {
		g.startMenu.Draw(screen)
		return
	}

	// Update screen dimensions
	coords.ScreenInfo.ScreenWidth = screen.Bounds().Dx()
	coords.ScreenInfo.ScreenHeight = screen.Bounds().Dy()
	coords.CoordManager.UpdateScreenDimensions(screen.Bounds().Dx(), screen.Bounds().Dy())

	// Phase 1: Render tactical map only when in tactical context
	if g.gameModeCoordinator.GetCurrentContext() == framework.ContextTactical {
		if coords.MAP_SCROLLING_ENABLED {
			maprender.DrawMapCentered(screen, &g.gameMap, g.playerData.Pos, config.Display.ZoomSquares)
			rendering.ProcessRenderablesInSquare(&g.gameMap, screen, g.playerData.Pos, config.Display.ZoomSquares, g.renderingCache)
		} else {
			maprender.DrawMap(screen, &g.gameMap)
			rendering.ProcessRenderables(&g.gameMap, screen, g.renderingCache)
		}

		vfx.VXHandler.DrawVisualEffects(screen)
	}

	// Phase 2: EbitenUI rendering (modal UI via coordinator)
	g.gameModeCoordinator.Render(screen)
}

// Layout returns the game's logical screen dimensions.
// It calculates canvas size based on tile size, dungeon dimensions, and device scale.
func (g *Game) Layout(w, h int) (int, int) {
	scale := ebiten.DeviceScaleFactor()
	canvasWidth := int(math.Ceil(float64(coords.ScreenInfo.TileSize*coords.ScreenInfo.DungeonWidth) * scale))
	canvasHeight := int(math.Ceil(float64(coords.ScreenInfo.TileSize*coords.ScreenInfo.DungeonHeight) * scale))
	return canvasWidth + config.Display.StaticUIOffset, canvasHeight
}

// main is the entry point for the game.
// It orchestrates initialization and starts the Ebiten game loop.
func main() {
	// Seed the game stream once, before anything rolls. Every launch gets a new
	// seed unless -seed names one; the seed is logged so that a run can be
	// repeated, and it is written to the save file.
	seedFlag := flag.Uint64("seed", 0, "seed for the game's random rolls (0 = a new seed each launch)")
	flag.Parse()
	seed := *seedFlag
	if seed == 0 {
		seed = common.NewEntropySeed()
	}
	common.SeedGame(seed)
	log.Printf("Game seed: %d (repeat this run with -seed %d)", seed, seed)

	// Setup profiling if enabled
	gamesetup.SetupBenchmarking()

	// Create and initialize game (shared systems only — mode-specific setup deferred).
	// This and the RunGame error below are the only places the game exits on failure.
	g, err := NewGame()
	if err != nil {
		log.Fatal(err)
	}

	g.startMenu = guistartmenu.NewStartMenu()
	g.showStartMenu = true

	// Configure window
	ebiten.SetWindowResizable(true)
	ebiten.SetWindowTitle("Tower")

	// Start game loop
	if err := ebiten.RunGame(g); err != nil {
		log.Fatal(err)
	}

	// Export overworld log on game exit (if not already exported by victory/defeat)
	ctx := core.GetContext()
	if ctx.Recorder != nil && ctx.Recorder.IsEnabled() && ctx.Recorder.EventCount() > 0 {
		if err := core.FinalizeRecording("Exit", "Game closed"); err != nil {
			fmt.Printf("WARNING: Failed to export overworld log on exit: %v\n", err)
		}
	}
}
