package encounter

import (
	"fmt"

	"game_main/campaign/overworld/core"
	"game_main/core/common"

	"github.com/bytearena/ecs"
)

// validateEncounterEntity checks that an encounter entity exists and has OverworldEncounterData.
// Used by OverworldCombatStarter and GarrisonDefenseStarter.
func validateEncounterEntity(
	manager *common.EntityManager,
	encounterID ecs.EntityID,
) (*core.OverworldEncounterData, error) {
	if encounterID == 0 {
		return nil, fmt.Errorf("invalid encounter ID: 0")
	}

	entity := manager.FindEntityByID(encounterID)
	if entity == nil {
		return nil, fmt.Errorf("encounter entity %d not found", encounterID)
	}

	data := common.GetComponentType[*core.OverworldEncounterData](entity, core.OverworldEncounterComponent)
	if data == nil {
		return nil, fmt.Errorf("encounter %d missing OverworldEncounterData", encounterID)
	}

	return data, nil
}
