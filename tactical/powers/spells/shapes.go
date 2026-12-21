package spells

import (
	"fmt"
	"game_main/core/coords"
	"game_main/templates"
)

// ShapeDirection is the facing of a directional area (a line or a cone).
type ShapeDirection int

const (
	DirectionUp ShapeDirection = iota
	DirectionUpRight
	DirectionRight
	DirectionDownRight
	DirectionDown
	DirectionDownLeft
	DirectionLeft
	DirectionUpLeft

	directionCount = 8

	// DefaultShapeDirection is the facing a directional area starts with.
	DefaultShapeDirection = DirectionDown
)

// RotateRight returns the next direction clockwise.
func RotateRight(dir ShapeDirection) ShapeDirection {
	return (dir + 1) % directionCount
}

// RotateLeft returns the next direction counterclockwise.
func RotateLeft(dir ShapeDirection) ShapeDirection {
	return (dir + directionCount - 1) % directionCount
}

// delta returns the per-step tile offset of a direction (screen coordinates: up is -Y).
func (dir ShapeDirection) delta() (dx, dy int) {
	switch dir {
	case DirectionUp:
		return 0, -1
	case DirectionUpRight:
		return 1, -1
	case DirectionRight:
		return 1, 0
	case DirectionDownRight:
		return 1, 1
	case DirectionDown:
		return 0, 1
	case DirectionDownLeft:
		return -1, 1
	case DirectionLeft:
		return -1, 0
	case DirectionUpLeft:
		return -1, -1
	default:
		return 0, 1
	}
}

// IsDirectional reports whether a shape's tiles depend on a facing.
func IsDirectional(shape *templates.JSONTargetArea) bool {
	return shape != nil && (shape.Type == "Line" || shape.Type == "Cone")
}

// AreaTiles returns the map tiles a spell's area covers when it is placed at
// origin facing dir. This is the one definition of AoE geometry: the targeting
// preview, the squads a cast affects and the tiles its visual effect plays on all
// come from it.
//
// Tiles outside the map are left out, so an area at the map's edge is clipped
// rather than wrapping to the opposite edge. Tiles are returned in a fixed order
// with no repeats.
//
// Shapes:
//   - Circle: every tile within Size tiles of origin (Euclidean).
//   - Square: Size x Size tiles around origin.
//   - Rectangle: Width x Height tiles around origin.
//   - Line: Length tiles starting at origin, running in dir.
//   - Cone: a quarter-circle wedge opening in dir, Length tiles deep. It starts
//     at origin and widens by one tile on each side per step, so it covers
//     Length x Length tiles (a length-3 cone is 1 + 3 + 5 = 9 tiles).
//   - nil or unknown: the origin tile only.
//
// For an even Square or Rectangle dimension the extra tile is on the right/bottom.
func AreaTiles(shape *templates.JSONTargetArea, origin coords.LogicalPosition, dir ShapeDirection) []coords.LogicalPosition {
	var tiles []coords.LogicalPosition
	add := func(x, y int) {
		if x < 0 || y < 0 || x >= coords.CoordManager.GetDungeonWidth() || y >= coords.CoordManager.GetDungeonHeight() {
			return
		}
		tiles = append(tiles, coords.LogicalPosition{X: x, Y: y})
	}

	if shape == nil {
		add(origin.X, origin.Y)
		return tiles
	}

	switch shape.Type {
	case "Circle":
		radius := shape.Size
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				if dx*dx+dy*dy <= radius*radius {
					add(origin.X+dx, origin.Y+dy)
				}
			}
		}
	case "Square":
		addBlock(add, origin, shape.Size, shape.Size)
	case "Rectangle":
		addBlock(add, origin, shape.Width, shape.Height)
	case "Line":
		dx, dy := dir.delta()
		for i := 0; i < shape.Length; i++ {
			add(origin.X+i*dx, origin.Y+i*dy)
		}
	case "Cone":
		addCone(add, origin, shape.Length, dir)
	default:
		add(origin.X, origin.Y)
	}
	return tiles
}

// addBlock adds a width x height block of tiles centred on origin. A dimension
// below 1 is treated as 1.
func addBlock(add func(x, y int), origin coords.LogicalPosition, width, height int) {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	left := origin.X - (width-1)/2
	top := origin.Y - (height-1)/2
	for y := top; y < top+height; y++ {
		for x := left; x < left+width; x++ {
			add(x, y)
		}
	}
}

// addCone adds a 90-degree wedge of tiles that starts at origin and opens in dir.
//
// Facing along an axis, step i (0-based) is a row 2i+1 tiles wide centred on the
// axis. Facing a diagonal, the same wedge is the length x length block whose
// corner is the origin. Either way the cone has length*length tiles and every
// tile in it is within length-1 steps of the origin.
func addCone(add func(x, y int), origin coords.LogicalPosition, length int, dir ShapeDirection) {
	dx, dy := dir.delta()

	if dx != 0 && dy != 0 {
		for a := 0; a < length; a++ {
			for b := 0; b < length; b++ {
				add(origin.X+a*dx, origin.Y+b*dy)
			}
		}
		return
	}

	// The sideways direction is the facing rotated a quarter turn.
	sideX, sideY := -dy, dx
	for i := 0; i < length; i++ {
		for j := -i; j <= i; j++ {
			add(origin.X+i*dx+j*sideX, origin.Y+i*dy+j*sideY)
		}
	}
}

// ValidateShape reports whether an area shape from spell data is one AreaTiles
// can draw, with the sizes that shape needs. Run at boot for every area spell.
func ValidateShape(shape *templates.JSONTargetArea) error {
	if shape == nil {
		return fmt.Errorf("no shape")
	}
	switch shape.Type {
	case "Circle", "Square":
		if shape.Size < 1 {
			return fmt.Errorf("a %s needs size of at least 1, got %d", shape.Type, shape.Size)
		}
	case "Rectangle":
		if shape.Width < 1 || shape.Height < 1 {
			return fmt.Errorf("a Rectangle needs width and height of at least 1, got %dx%d", shape.Width, shape.Height)
		}
	case "Line", "Cone":
		if shape.Length < 1 {
			return fmt.Errorf("a %s needs length of at least 1, got %d", shape.Type, shape.Length)
		}
	default:
		return fmt.Errorf("unknown shape type %q, expected Circle, Square, Rectangle, Line or Cone", shape.Type)
	}
	return nil
}
