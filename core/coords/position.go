// Package coords provides unified coordinate system types and utilities.
package coords

import (
	"math"
)

// LogicalPosition represents a position in the game world (tile-based coordinates).
// All game entities, map coordinates, and movement targets use this type.
type LogicalPosition struct {
	X, Y int
}

// PixelPosition represents screen/pixel coordinates (only used for rendering).
// This is kept separate as it serves a different purpose from logical coordinates.
type PixelPosition struct {
	X, Y int
}

// ManhattanDistance calculates the Manhattan distance between two logical positions.
func (p *LogicalPosition) ManhattanDistance(other *LogicalPosition) int {
	xDist := math.Abs(float64(p.X - other.X))
	yDist := math.Abs(float64(p.Y - other.Y))
	return int(xDist) + int(yDist)
}

// ChebyshevDistance calculates the Chebyshev distance between two logical positions.
func (p *LogicalPosition) ChebyshevDistance(other *LogicalPosition) int {
	xDist := math.Abs(float64(p.X - other.X))
	yDist := math.Abs(float64(p.Y - other.Y))
	return int(math.Max(xDist, yDist))
}
