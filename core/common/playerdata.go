package common

import (
	"game_main/core/coords"

	"github.com/bytearena/ecs"
)

// Component markers
var (
	PlayerComponent *ecs.Component // Marks player entity
)

// Player is a component marker for player entities
type Player struct {
}

// PlayerData holds all player information that needs to be easily accessible.
// This may work as a singleton.
type PlayerData struct {
	PlayerEntityID ecs.EntityID
	Pos            *coords.LogicalPosition
}
