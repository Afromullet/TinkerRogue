package spells

import (
	"game_main/core/common"
)

// init registers the spell subsystem with the ECS component registry.
func init() {
	common.RegisterSubsystem(func(em *common.EntityManager) {
		ManaComponent = em.World.NewComponent()
		SpellBookComponent = em.World.NewComponent()
	})
}
