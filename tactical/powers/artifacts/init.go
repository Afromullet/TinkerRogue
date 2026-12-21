package artifacts

import (
	"game_main/core/common"

	"github.com/bytearena/ecs"
)

func init() {
	common.RegisterSubsystem(func(em *common.EntityManager) {
		EquipmentComponent = em.World.NewComponent()
		ArtifactInventoryComponent = em.World.NewComponent()
		equipmentTag = ecs.BuildTag(EquipmentComponent)

		ArtifactChargeComponent = em.World.NewComponent()
		PendingArtifactEffectsComponent = em.World.NewComponent()
		artifactChargeTag = ecs.BuildTag(ArtifactChargeComponent)
		pendingEffectsTag = ecs.BuildTag(PendingArtifactEffectsComponent)
	})
}
