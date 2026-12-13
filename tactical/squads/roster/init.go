package roster

import (
	"game_main/core/common"

	"github.com/bytearena/ecs"
)

// Tags for finding every roster in the world (used by PruneDisposed).
var (
	unitRosterTag  ecs.Tag
	squadRosterTag ecs.Tag
)

// init registers the roster subsystem with the ECS component registry.
func init() {
	common.RegisterSubsystem(func(em *common.EntityManager) {
		UnitRosterComponent = em.World.NewComponent()
		SquadRosterComponent = em.World.NewComponent()
		unitRosterTag = ecs.BuildTag(UnitRosterComponent)
		squadRosterTag = ecs.BuildTag(SquadRosterComponent)
	})
}
