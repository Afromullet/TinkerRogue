package chunks

import (
	"encoding/json"
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/setup/savesystem"
	"game_main/tactical/commander"
	rstr "game_main/tactical/squads/roster"

	"github.com/bytearena/ecs"
)

func init() {
	savesystem.RegisterChunk(&PlayerChunk{})
}

// PlayerChunk saves/loads the player entity: position, attributes, resources,
// unit roster, and commander roster. Artifact inventory is handled by GearChunk.
type PlayerChunk struct{}

func (c *PlayerChunk) ChunkID() string   { return "player" }
func (c *PlayerChunk) ChunkVersion() int { return 1 }

// --- Serialization structs ---

type savedPlayer struct {
	EntityID  ecs.EntityID     `json:"entityID"`
	Position  savedPosition    `json:"position"`
	Attrs     savedAttributes  `json:"attributes"`
	Resources savedResources   `json:"resources"`
	UnitRos   *savedUnitRoster `json:"unitRoster,omitempty"`
	CmdRos    *savedCmdRoster  `json:"commanderRoster,omitempty"`
}

type savedResources struct {
	Gold  int `json:"gold"`
	Iron  int `json:"iron"`
	Wood  int `json:"wood"`
	Stone int `json:"stone"`
}

// savedUnitRoster is the list of units the player owns. Units that are in a squad
// are saved by the squad chunk; the ones that are not are saved here, in
// ReserveUnits, so every owned unit comes back on load.
type savedUnitRoster struct {
	MaxUnits     int                `json:"maxUnits"`
	UnitIDs      []ecs.EntityID     `json:"unitIDs"`
	ReserveUnits []savedSquadMember `json:"reserveUnits,omitempty"`

	// Legacy: saves written before 2026-12-13 grouped the IDs by unit type and
	// did not save units outside squads. Read only.
	Entries []savedUnitRosterEntry `json:"entries,omitempty"`
}

type savedUnitRosterEntry struct {
	UnitEntities []ecs.EntityID `json:"unitEntities"`
}

type savedCmdRoster struct {
	CommanderIDs  []ecs.EntityID `json:"commanderIDs"`
	MaxCommanders int            `json:"maxCommanders"`
}

// --- Save ---

func (c *PlayerChunk) Save(em *common.EntityManager) (json.RawMessage, error) {
	results := em.World.Query(common.PlayerTag)
	if len(results) == 0 {
		// No player entity exists — nothing to save
		return nil, nil
	}

	entity := results[0].Entity
	entityID := entity.GetID()

	sp := savedPlayer{EntityID: entityID}

	// Position
	if pos := common.GetComponentType[*coords.LogicalPosition](entity, common.PositionComponent); pos != nil {
		sp.Position = positionToSaved(pos)
	}

	// Attributes
	if attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent); attr != nil {
		sp.Attrs = attributesToSaved(attr)
	}

	// Resources
	if res := common.GetComponentType[*common.ResourceStockpile](entity, common.ResourceStockpileComponent); res != nil {
		sp.Resources = savedResources{
			Gold: res.Gold, Iron: res.Iron, Wood: res.Wood, Stone: res.Stone,
		}
	}

	// Unit Roster
	if roster := common.GetComponentType[*rstr.UnitRoster](entity, rstr.UnitRosterComponent); roster != nil {
		sur := &savedUnitRoster{MaxUnits: roster.MaxUnits}
		for _, unitID := range roster.UnitIDs {
			unitEntity := em.FindEntityByID(unitID)
			if unitEntity == nil {
				continue // disposed; not worth saving an ID that resolves to nothing
			}
			sur.UnitIDs = append(sur.UnitIDs, unitID)
			if rstr.IsUnitAvailable(em, unitID) {
				sur.ReserveUnits = append(sur.ReserveUnits, saveSquadMember(unitEntity, unitID, em))
			}
		}
		sp.UnitRos = sur
	}

	// Commander Roster
	if cmdRoster := common.GetComponentType[*commander.CommanderRosterData](entity, commander.CommanderRosterComponent); cmdRoster != nil {
		sp.CmdRos = &savedCmdRoster{
			CommanderIDs:  make([]ecs.EntityID, len(cmdRoster.CommanderIDs)),
			MaxCommanders: cmdRoster.MaxCommanders,
		}
		copy(sp.CmdRos.CommanderIDs, cmdRoster.CommanderIDs)
	}

	return json.Marshal(sp)
}

// --- Load ---

func (c *PlayerChunk) Load(em *common.EntityManager, data json.RawMessage, idMap *savesystem.EntityIDMap) error {
	var sp savedPlayer
	if err := json.Unmarshal(data, &sp); err != nil {
		return fmt.Errorf("failed to unmarshal player data: %w", err)
	}

	pos := savedToPosition(sp.Position)
	attr := savedToAttributes(sp.Attrs)

	entity := em.World.NewEntity()
	entity.
		AddComponent(common.PlayerComponent, &common.Player{}).
		AddComponent(common.AttributeComponent, &attr).
		AddComponent(common.ResourceStockpileComponent, &common.ResourceStockpile{
			Gold: sp.Resources.Gold, Iron: sp.Resources.Iron,
			Wood: sp.Resources.Wood, Stone: sp.Resources.Stone,
		})

	// Atomically add position component and register with position system
	em.RegisterEntityPosition(entity, pos)

	newID := entity.GetID()
	idMap.Register(sp.EntityID, newID)

	// Rebuild unit roster (entity IDs remapped in RemapIDs)
	if sp.UnitRos != nil {
		roster := rstr.NewUnitRoster(sp.UnitRos.MaxUnits)
		roster.UnitIDs = append(roster.UnitIDs, sp.UnitRos.UnitIDs...)
		for _, se := range sp.UnitRos.Entries {
			roster.UnitIDs = append(roster.UnitIDs, se.UnitEntities...)
		}
		entity.AddComponent(rstr.UnitRosterComponent, roster)

		// Units outside squads exist nowhere else in the save.
		for _, unit := range sp.UnitRos.ReserveUnits {
			loadUnit(em, unit, idMap)
		}
	}

	// Commander roster (IDs remapped in RemapIDs)
	if sp.CmdRos != nil {
		cmdRoster := &commander.CommanderRosterData{
			CommanderIDs:  make([]ecs.EntityID, len(sp.CmdRos.CommanderIDs)),
			MaxCommanders: sp.CmdRos.MaxCommanders,
		}
		copy(cmdRoster.CommanderIDs, sp.CmdRos.CommanderIDs)
		entity.AddComponent(commander.CommanderRosterComponent, cmdRoster)
	}

	return nil
}

// --- RemapIDs ---

func (c *PlayerChunk) RemapIDs(em *common.EntityManager, idMap *savesystem.EntityIDMap) error {
	results := em.World.Query(common.PlayerTag)
	if len(results) == 0 {
		return nil
	}

	entity := results[0].Entity

	// Remap unit roster entity IDs
	if roster := common.GetComponentType[*rstr.UnitRoster](entity, rstr.UnitRosterComponent); roster != nil {
		// An ID that does not resolve is a unit the save never contained (older
		// saves did not store units outside squads). Drop it rather than own "unit 0".
		remapped := make([]ecs.EntityID, 0, len(roster.UnitIDs))
		for _, oldID := range roster.UnitIDs {
			if newID := idMap.Remap(oldID); newID != 0 {
				remapped = append(remapped, newID)
			}
		}
		roster.UnitIDs = remapped
	}

	// Remap commander roster IDs
	if cmdRoster := common.GetComponentType[*commander.CommanderRosterData](entity, commander.CommanderRosterComponent); cmdRoster != nil {
		cmdRoster.CommanderIDs = idMap.RemapSlice(cmdRoster.CommanderIDs)
	}

	return nil
}
