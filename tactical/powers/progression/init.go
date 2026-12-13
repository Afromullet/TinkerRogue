package progression

import (
	"game_main/core/common"
)

func init() {
	common.RegisterSubsystem(func(em *common.EntityManager) {
		ProgressionComponent = em.World.NewComponent()
	})
}
