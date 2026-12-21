package worldmapcore

import (
	"game_main/core/common"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

// TileImageSet holds all images needed for tile rendering
type TileImageSet struct {
	WallImages  []*ebiten.Image
	FloorImages []*ebiten.Image
	BiomeImages map[Biome]*BiomeTileSet
	POIImages   map[string]*ebiten.Image
}

// BiomeTileSet holds images for a specific biome
type BiomeTileSet struct {
	WallImages  []*ebiten.Image
	FloorImages []*ebiten.Image
}

// LoadTileImages loads all tile images from disk and returns a TileImageSet.
// Panics if the default floor or wall assets are missing — the game
// is unrunnable without these. Biome-specific and POI directories are
// optional; missing entries fall back to the defaults at draw time.
func LoadTileImages() TileImageSet {
	images := TileImageSet{
		WallImages:  make([]*ebiten.Image, 0),
		FloorImages: make([]*ebiten.Image, 0),
		BiomeImages: make(map[Biome]*BiomeTileSet),
		POIImages:   make(map[string]*ebiten.Image),
	}

	// Load floor tiles
	floorDir := defaultFloorPath()
	if files, err := os.ReadDir(floorDir); err == nil {
		for _, file := range files {
			if !file.IsDir() {
				imagePath := filepath.Join(floorDir, file.Name())
				if floor, _, err := ebitenutil.NewImageFromFile(imagePath); err == nil {
					images.FloorImages = append(images.FloorImages, floor)
				}
			}
		}
	}
	if len(images.FloorImages) == 0 {
		panic("worldmapcore: no floor tiles loaded from " + floorDir)
	}

	// Load wall tiles
	wallDir := defaultWallPath()
	if files, err := os.ReadDir(wallDir); err == nil {
		for _, file := range files {
			if !file.IsDir() {
				imagePath := filepath.Join(wallDir, file.Name())
				if wall, _, err := ebitenutil.NewImageFromFile(imagePath); err == nil {
					images.WallImages = append(images.WallImages, wall)
				}
			}
		}
	}
	if len(images.WallImages) == 0 {
		panic("worldmapcore: no wall tiles loaded from " + wallDir)
	}

	// Load biome-specific images (optional — fall back to defaults at draw time)
	for _, biome := range allBiomes {
		images.BiomeImages[biome] = loadBiomeTiles(biome)
	}

	// Load POI-specific images (optional)
	for poiType := range poiAssetConfig {
		assetPath := poiAssetPath(poiType)
		if img, _, err := ebitenutil.NewImageFromFile(assetPath); err == nil {
			images.POIImages[poiType] = img
		}
	}

	return images
}

// loadBiomeTiles loads floor and wall images for a specific biome
func loadBiomeTiles(biome Biome) *BiomeTileSet {
	biomeTiles := &BiomeTileSet{
		WallImages:  make([]*ebiten.Image, 0),
		FloorImages: make([]*ebiten.Image, 0),
	}

	// Load floor tiles for this biome
	floorDir := biomeFloorPath(biome)
	if files, err := os.ReadDir(floorDir); err == nil {
		for _, file := range files {
			if !file.IsDir() {
				imagePath := filepath.Join(floorDir, file.Name())
				if img, _, err := ebitenutil.NewImageFromFile(imagePath); err == nil {
					biomeTiles.FloorImages = append(biomeTiles.FloorImages, img)
				}
			}
		}
	}

	// Load wall tiles for this biome
	wallDir := biomeWallPath(biome)
	if files, err := os.ReadDir(wallDir); err == nil {
		for _, file := range files {
			if !file.IsDir() {
				imagePath := filepath.Join(wallDir, file.Name())
				if img, _, err := ebitenutil.NewImageFromFile(imagePath); err == nil {
					biomeTiles.WallImages = append(biomeTiles.WallImages, img)
				}
			}
		}
	}

	return biomeTiles
}

// SelectTileImage picks the appropriate image for a tile based on its type, biome, and POI.
// Used by the save system to reconstruct tile images on load.
func SelectTileImage(images TileImageSet, tileType TileType, biome Biome, poiType string) *ebiten.Image {
	if poiType != "" {
		if img, ok := images.POIImages[poiType]; ok {
			return img
		}
	}

	switch tileType {
	case FLOOR:
		return selectBiomeFloorImage(images, biome)
	default: // WALL
		return selectBiomeWallImage(images, biome)
	}
}

func selectBiomeFloorImage(images TileImageSet, biome Biome) *ebiten.Image {
	if biomeTiles, ok := images.BiomeImages[biome]; ok && len(biomeTiles.FloorImages) > 0 {
		return PickTileImage(biomeTiles.FloorImages)
	}
	return PickTileImage(images.FloorImages)
}

func selectBiomeWallImage(images TileImageSet, biome Biome) *ebiten.Image {
	if biomeTiles, ok := images.BiomeImages[biome]; ok && len(biomeTiles.WallImages) > 0 {
		return PickTileImage(biomeTiles.WallImages)
	}
	return PickTileImage(images.WallImages)
}

// tileVariety chooses between interchangeable images for a tile. Which grass
// image a tile shows is presentation, so it has its own stream and never moves
// the game stream (the save path picks images again on every load).
var tileVariety = common.NewStream(1)

// SeedTileVariety restarts the tile image stream. Generators call it with their
// own seed so that a seeded map also looks the same.
func SeedTileVariety(seed uint64) {
	tileVariety = common.NewStream(seed)
}

// PickTileImage returns one of the images, or nil if there are none.
func PickTileImage(images []*ebiten.Image) *ebiten.Image {
	if len(images) == 0 {
		return nil
	}
	return images[tileVariety.RandomInt(len(images))]
}
