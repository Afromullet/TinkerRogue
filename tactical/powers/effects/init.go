package effects

import (
	"game_main/core/common"
)

func init() {
	common.RegisterSubsystem(func(em *common.EntityManager) {
		ActiveEffectsComponent = em.World.NewComponent()
	})
}
