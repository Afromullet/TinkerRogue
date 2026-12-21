package worldgen

import (
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/world/worldmapcore"
)

// RoomsCorridorsConfig holds parameters for the rooms-and-corridors generator.
// Loaded from the rooms_corridors section of mapgenconfig.json (see config.go).
type RoomsCorridorsConfig struct {
	MinRoomSize int   `json:"minRoomSize"`
	MaxRoomSize int   `json:"maxRoomSize"`
	MaxRooms    int   `json:"maxRooms"`
	Seed        int64 `json:"-"` // 0 = draw the seed from the game stream
}

// RoomsAndCorridorsGenerator implements the classic roguelike generation
type RoomsAndCorridorsGenerator struct {
	config RoomsCorridorsConfig
	rng    *common.Stream // private stream of the map being generated; set by Generate
}

// NewRoomsAndCorridorsGenerator creates a new rooms-and-corridors generator
func NewRoomsAndCorridorsGenerator(config RoomsCorridorsConfig) *RoomsAndCorridorsGenerator {
	return &RoomsAndCorridorsGenerator{config: config}
}

func (g *RoomsAndCorridorsGenerator) Name() string {
	return "rooms_corridors"
}

func (g *RoomsAndCorridorsGenerator) Generate(ctx worldmapcore.GenContext, images worldmapcore.TileImageSet) worldmapcore.GenerationResult {
	g.rng, _ = startStream(g.config.Seed)

	result := worldmapcore.GenerationResult{
		Tiles:          CreateEmptyTiles(ctx, images),
		Rooms:          make([]worldmapcore.Rect, 0, g.config.MaxRooms),
		ValidPositions: make([]coords.LogicalPosition, 0),
	}

	// Generate rooms with collision detection
	for idx := 0; idx < g.config.MaxRooms; idx++ {
		room := g.generateRandomRoom(ctx.Width, ctx.Height)

		if g.canPlaceRoom(room, result.Rooms) {
			CarveRoom(&result, room, ctx.Width, images)

			// Connect to previous room if not the first
			if len(result.Rooms) > 0 {
				prevRoom := result.Rooms[len(result.Rooms)-1]
				g.connectRooms(&result, prevRoom, room, ctx.Width, images)
			}

			result.Rooms = append(result.Rooms, room)
		}
	}

	return result
}

// generateRandomRoom creates a room with random size and position
func (g *RoomsAndCorridorsGenerator) generateRandomRoom(mapWidth, mapHeight int) worldmapcore.Rect {
	w := g.rng.GetRandomBetween(g.config.MinRoomSize, g.config.MaxRoomSize)
	h := g.rng.GetRandomBetween(g.config.MinRoomSize, g.config.MaxRoomSize)
	x := g.rng.GetDiceRoll(mapWidth - w - 1)
	y := g.rng.GetDiceRoll(mapHeight - h - 1)
	return worldmapcore.NewRect(x, y, w, h)
}

// canPlaceRoom checks if room overlaps with any existing rooms
func (g *RoomsAndCorridorsGenerator) canPlaceRoom(room worldmapcore.Rect, existing []worldmapcore.Rect) bool {
	for _, other := range existing {
		if room.Intersect(other) {
			return false
		}
	}
	return true
}

// connectRooms creates L-shaped corridor between two rooms
func (g *RoomsAndCorridorsGenerator) connectRooms(result *worldmapcore.GenerationResult, room1, room2 worldmapcore.Rect, width int, images worldmapcore.TileImageSet) {
	x1, y1 := room1.Center()
	x2, y2 := room2.Center()

	// Randomly choose L-shape orientation
	if g.rng.GetDiceRoll(2) == 2 {
		CarveHorizontalTunnel(result, x1, x2, y1, width, images)
		CarveVerticalTunnel(result, y1, y2, x2, width, images)
	} else {
		CarveVerticalTunnel(result, y1, y2, x1, width, images)
		CarveHorizontalTunnel(result, x1, x2, y2, width, images)
	}
}

// Register this generator on package initialization
func init() {
	RegisterGenerator(roomsCorridorsGenerator)
}
