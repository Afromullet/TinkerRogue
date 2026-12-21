package spells

import (
	"game_main/core/coords"

	"github.com/bytearena/ecs"
)

// Component and tag variables
var (
	ManaComponent *ecs.Component
)

// ManaData tracks a squad's mana pool.
// Mana persists across battles, making mana management a strategic overworld decision.
// The squad leader uses this pool to cast spells.
type ManaData struct {
	CurrentMana int
	MaxMana     int
}

// SpellTarget says where a spell is aimed. A single-target spell uses SquadID; an
// area spell uses Position (where the area is placed) and Direction (its facing,
// for lines and cones).
type SpellTarget struct {
	SquadID   ecs.EntityID
	Position  coords.LogicalPosition
	Direction ShapeDirection
}

// SpellCastResult contains the outcome of casting a spell.
type SpellCastResult struct {
	Success          bool
	ErrorReason      string
	TotalDamageDealt int
	AffectedSquadIDs []ecs.EntityID
	SquadsDestroyed  []ecs.EntityID

	// AffectedTiles is the area an area spell covered, as placed and rotated.
	// Empty for single-target spells.
	AffectedTiles []coords.LogicalPosition
}
