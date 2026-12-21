package effects

import (
	"game_main/core/common"

	"github.com/bytearena/ecs"
)

// activeEffectsTag finds every entity that carries effects (used by RemoveAllEffectsInWorld).
var activeEffectsTag ecs.Tag

func init() {
	common.RegisterSubsystem(func(em *common.EntityManager) {
		ActiveEffectsComponent = em.World.NewComponent()
		activeEffectsTag = ecs.BuildTag(ActiveEffectsComponent)
	})
}
