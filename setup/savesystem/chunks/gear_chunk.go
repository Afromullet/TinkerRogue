package chunks

import (
	"encoding/json"
	"fmt"
	"game_main/core/common"
	"game_main/setup/savesystem"
	"game_main/tactical/powers/artifacts"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

func init() {
	savesystem.RegisterChunk(&GearChunk{})
}

// GearChunk saves/loads artifact inventory and equipment data.
// Artifact inventory lives on the player entity; equipment lives on squad entities.
// Since these components attach to entities created by other chunks, the actual
// component attachment happens in RemapIDs (after all entities exist).
// Intermediate data between Load and RemapIDs is stored in EntityIDMap.LoadContext
// so the chunk struct remains stateless.
type GearChunk struct{}

func (c *GearChunk) ChunkID() string   { return "gear" }
func (c *GearChunk) ChunkVersion() int { return 1 }

// --- Serialization structs ---

type savedGearChunkData struct {
	Inventory *savedArtifactInventory `json:"inventory,omitempty"`
	Equipment []savedEquipment        `json:"equipment,omitempty"`
}

type savedArtifactInventory struct {
	OwnerEntityID ecs.EntityID   `json:"ownerEntityID"`
	MaxArtifacts  int            `json:"maxArtifacts"`
	Owned         map[string]int `json:"owned,omitempty"` // artifact ID -> copies owned

	// Legacy: saves written before 2026-12-13 listed one entry per copy with the
	// squad carrying it. Only the number of entries is used now; which squad
	// carries what is in the equipment list. Read only.
	OwnedArtifacts map[string][]savedArtifactInstance `json:"ownedArtifacts,omitempty"`
}

type savedArtifactInstance struct{}

type savedEquipment struct {
	SquadEntityID     ecs.EntityID `json:"squadEntityID"`
	EquippedArtifacts []string     `json:"equippedArtifacts"`
	MaxSlots          int          `json:"maxSlots"`
}

// --- Save ---

func (c *GearChunk) Save(em *common.EntityManager) (json.RawMessage, error) {
	chunkData := savedGearChunkData{}

	// Find artifact inventory on the player entity
	{
		results := em.World.Query(common.PlayerTag)
		if len(results) > 0 {
			entity := results[0].Entity
			if inv := common.GetComponentType[*artifacts.ArtifactInventoryData](entity, artifacts.ArtifactInventoryComponent); inv != nil {
				si := &savedArtifactInventory{
					OwnerEntityID: entity.GetID(),
					MaxArtifacts:  inv.MaxArtifacts,
					Owned:         make(map[string]int, len(inv.Owned)),
				}
				for defID, copies := range inv.Owned {
					si.Owned[defID] = copies
				}
				chunkData.Inventory = si
			}
		}
	}

	// Save equipment data from all squads
	for _, result := range em.World.Query(squadcore.SquadTag) {
		entity := result.Entity
		if equipData := common.GetComponentType[*artifacts.EquipmentData](entity, artifacts.EquipmentComponent); equipData != nil {
			se := savedEquipment{
				SquadEntityID:     entity.GetID(),
				EquippedArtifacts: make([]string, len(equipData.EquippedArtifacts)),
				MaxSlots:          equipData.MaxSlots,
			}
			copy(se.EquippedArtifacts, equipData.EquippedArtifacts)
			chunkData.Equipment = append(chunkData.Equipment, se)
		}
	}

	return json.Marshal(chunkData)
}

// --- Load ---

const gearLoadContextKey = "gear_pending_data"

func (c *GearChunk) Load(em *common.EntityManager, data json.RawMessage, idMap *savesystem.EntityIDMap) error {
	var chunkData savedGearChunkData
	if err := json.Unmarshal(data, &chunkData); err != nil {
		return fmt.Errorf("failed to unmarshal gear data: %w", err)
	}

	// Store in LoadContext for RemapIDs phase (player/squad entities may not exist yet)
	idMap.LoadContext[gearLoadContextKey] = &chunkData
	return nil
}

// --- RemapIDs ---

func (c *GearChunk) RemapIDs(em *common.EntityManager, idMap *savesystem.EntityIDMap) error {
	raw, ok := idMap.LoadContext[gearLoadContextKey]
	if !ok {
		return nil
	}
	pendingData := raw.(*savedGearChunkData)
	delete(idMap.LoadContext, gearLoadContextKey)

	// Attach artifact inventory to the player entity
	if pendingData.Inventory != nil {
		si := pendingData.Inventory
		newOwnerID := idMap.Remap(si.OwnerEntityID)
		if newOwnerID != 0 {
			ownerEntity := em.FindEntityByID(newOwnerID)
			if ownerEntity != nil {
				inv := artifacts.NewArtifactInventory(si.MaxArtifacts)
				for defID, copies := range si.Owned {
					inv.Owned[defID] = copies
				}
				for defID, legacyInstances := range si.OwnedArtifacts {
					inv.Owned[defID] += len(legacyInstances)
				}
				ownerEntity.AddComponent(artifacts.ArtifactInventoryComponent, inv)
			}
		}
	}

	// Attach equipment to squad entities
	for _, se := range pendingData.Equipment {
		newSquadID := idMap.Remap(se.SquadEntityID)
		if newSquadID == 0 {
			continue
		}
		squadEntity := em.FindEntityByID(newSquadID)
		if squadEntity == nil {
			continue
		}
		equippedArtifacts := make([]string, len(se.EquippedArtifacts))
		copy(equippedArtifacts, se.EquippedArtifacts)
		squadEntity.AddComponent(artifacts.EquipmentComponent, &artifacts.EquipmentData{
			EquippedArtifacts: equippedArtifacts,
			MaxSlots:          se.MaxSlots,
		})
	}

	return nil
}
