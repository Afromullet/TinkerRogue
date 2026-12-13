package worldmapcore

import (
	"game_main/core/coords"
	"game_main/visual/graphics"

	"github.com/hajimehoshi/ebiten/v2"
)

type TileType int

const (
	WALL TileType = iota
	FLOOR
)

// TileCords keeps track of the x,y coordinates in the TileMap
type Tile struct {
	PixelX    int
	PixelY    int
	TileCords coords.LogicalPosition
	Blocked   bool
	Image     *ebiten.Image // Exported for rendering package
	TileType  TileType
	cm        graphics.ColorMatrix
	Biome     Biome  // Terrain biome (default BiomeGrassland)
	POIType   string // POI type at this tile (POITown, POITemple, etc.), empty if not a POI
}

func NewTile(pixelX, pixelY int, tileCords coords.LogicalPosition, blocked bool, img *ebiten.Image, tileType TileType) Tile {

	tile := Tile{
		PixelX:    pixelX,
		PixelY:    pixelY,
		TileCords: tileCords,
		Blocked:   blocked,
		Image:     img,
		TileType:  tileType,
		cm:        graphics.ColorMatrix{}}

	return tile
}

func (t *Tile) SetColorMatrix(c graphics.ColorMatrix) {

	t.cm = c
}

func (t *Tile) GetColorMatrix() graphics.ColorMatrix {
	return t.cm
}
