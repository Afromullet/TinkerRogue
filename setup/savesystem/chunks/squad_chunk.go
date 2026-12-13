package chunks

import (
	"encoding/json"
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/setup/savesystem"
	"game_main/tactical/powers/spells"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"
	"game_main/tactical/squads/unitprogression"
	"game_main/templates"

	"github.com/bytearena/ecs"
)

func init() {
	savesystem.RegisterChunk(&SquadChunk{})
}

// SquadChunk saves/loads all squad entities and their unit members.
type SquadChunk struct{}

func (c *SquadChunk) ChunkID() string   { return "squads" }
func (c *SquadChunk) ChunkVersion() int { return 1 }

// --- Serialization structs ---

type savedSquadChunkData struct {
	Squads []savedSquad `json:"squads"`
}

type savedSquad struct {
	EntityID           ecs.EntityID       `json:"entityID"`
	Name               string             `json:"name"`
	IsDeployed         bool               `json:"isDeployed"`
	GarrisonedAtNodeID ecs.EntityID       `json:"garrisonedAtNodeID"`
	Position           savedPosition      `json:"position"`
	Members            []savedSquadMember `json:"members"`
	Mana               *savedSquadMana    `json:"mana,omitempty"`
	SpellBook          *savedSpellBook    `json:"spellBook,omitempty"`
}

type savedSquadMana struct {
	CurrentMana int `json:"currentMana"`
	MaxMana     int `json:"maxMana"`
}

type savedSpellBook struct {
	SpellIDs []string `json:"spellIDs"`
}

func spellIDsToStrings(ids []templates.SpellID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

func stringsToSpellIDs(ids []string) []templates.SpellID {
	out := make([]templates.SpellID, len(ids))
	for i, id := range ids {
		out[i] = templates.SpellID(id)
	}
	return out
}

type savedSquadMember struct {
	EntityID  ecs.EntityID      `json:"entityID"`
	SquadID   ecs.EntityID      `json:"squadID"`
	Name      string            `json:"name"`
	UnitType  string            `json:"unitType"`
	Attrs     savedAttributes   `json:"attributes"`
	GridPos   savedGridPosition `json:"gridPosition"`
	Role      int               `json:"role"`
	TargetRow *savedTargetRow   `json:"targetRow,omitempty"`
	Cover     *savedCover       `json:"cover,omitempty"`
	// Legacy: saves written before 2026-12-13 kept the real values here and only
	// defaults in Attrs. New saves carry both stats in Attrs alone.
	AttackRange   int              `json:"attackRange,omitempty"`
	MovementSpeed int              `json:"movementSpeed,omitempty"`
	Experience    *savedExperience `json:"experience,omitempty"`
	StatGrowth    *savedStatGrowth `json:"statGrowth,omitempty"`
	Leader        *savedLeader     `json:"leader,omitempty"`
}

type savedGridPosition struct {
	AnchorRow int `json:"anchorRow"`
	AnchorCol int `json:"anchorCol"`
	Width     int `json:"width"`
	Height    int `json:"height"`
}

type savedTargetRow struct {
	AttackType  int      `json:"attackType"`
	TargetCells [][2]int `json:"targetCells,omitempty"`
}

type savedCover struct {
	CoverValue     float64 `json:"coverValue"`
	CoverRange     int     `json:"coverRange"`
	RequiresActive bool    `json:"requiresActive"`
}

type savedExperience struct {
	Level         int `json:"level"`
	CurrentXP     int `json:"currentXP"`
	XPToNextLevel int `json:"xpToNextLevel"`
}

type savedStatGrowth struct {
	Strength   string `json:"strength"`
	Dexterity  string `json:"dexterity"`
	Magic      string `json:"magic"`
	Leadership string `json:"leadership"`
	Armor      string `json:"armor"`
	Weapon     string `json:"weapon"`
}

// savedLeader marks the squad leader. It is an (empty) object rather than a
// bool so that saves written before LeaderData lost its fields still load.
type savedLeader struct{}

// --- Save ---

func (c *SquadChunk) Save(em *common.EntityManager) (json.RawMessage, error) {
	chunkData := savedSquadChunkData{}

	for _, result := range em.World.Query(squadcore.SquadTag) {
		entity := result.Entity
		squadData := common.GetComponentType[*squadcore.SquadData](entity, squadcore.SquadComponent)
		if squadData == nil {
			continue
		}

		ss := savedSquad{
			EntityID:           entity.GetID(),
			Name:               squadData.Name,
			IsDeployed:         squadData.IsDeployed,
			GarrisonedAtNodeID: squadData.GarrisonedAtNodeID,
		}

		if pos := common.GetComponentType[*coords.LogicalPosition](entity, common.PositionComponent); pos != nil {
			ss.Position = positionToSaved(pos)
		}

		// Save mana and spellbook if present
		if mana := common.GetComponentType[*spells.ManaData](entity, spells.ManaComponent); mana != nil {
			ss.Mana = &savedSquadMana{CurrentMana: mana.CurrentMana, MaxMana: mana.MaxMana}
		}
		if sb := common.GetComponentType[*spells.SpellBookData](entity, spells.SpellBookComponent); sb != nil {
			ss.SpellBook = &savedSpellBook{SpellIDs: spellIDsToStrings(sb.SpellIDs)}
		}

		// Save all member units
		unitIDs := squadcore.GetUnitIDsInSquad(entity.GetID(), em)
		for _, unitID := range unitIDs {
			unitEntity := em.FindEntityByID(unitID)
			if unitEntity == nil {
				continue
			}
			sm := saveSquadMember(unitEntity, unitID, em)
			ss.Members = append(ss.Members, sm)
		}

		chunkData.Squads = append(chunkData.Squads, ss)
	}

	return json.Marshal(chunkData)
}

func saveSquadMember(entity *ecs.Entity, entityID ecs.EntityID, em *common.EntityManager) savedSquadMember {
	sm := savedSquadMember{EntityID: entityID}

	if memberData := common.GetComponentType[*squadcore.SquadMemberData](entity, squadcore.SquadMemberComponent); memberData != nil {
		sm.SquadID = memberData.SquadID
	}

	if nameData := common.GetComponentType[*common.Name](entity, common.NameComponent); nameData != nil {
		sm.Name = nameData.NameStr
	}

	if utData := common.GetComponentType[*squadcore.UnitTypeData](entity, squadcore.UnitTypeComponent); utData != nil {
		sm.UnitType = utData.UnitType
	}

	if attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent); attr != nil {
		sm.Attrs = attributesToSaved(attr)
	}

	if gp := common.GetComponentType[*squadcore.GridPositionData](entity, squadcore.GridPositionComponent); gp != nil {
		sm.GridPos = savedGridPosition{
			AnchorRow: gp.AnchorRow, AnchorCol: gp.AnchorCol,
			Width: gp.CellWidth, Height: gp.CellHeight,
		}
	}

	if roleData := common.GetComponentType[*squadcore.UnitRoleData](entity, squadcore.UnitRoleComponent); roleData != nil {
		sm.Role = int(roleData.Role)
	}

	if trData := common.GetComponentType[*squadcore.TargetRowData](entity, squadcore.TargetRowComponent); trData != nil {
		sm.TargetRow = &savedTargetRow{
			AttackType:  int(trData.AttackType),
			TargetCells: trData.TargetCells,
		}
	}

	if coverData := common.GetComponentType[*squadcore.CoverData](entity, squadcore.CoverComponent); coverData != nil {
		sm.Cover = &savedCover{
			CoverValue: coverData.CoverValue, CoverRange: coverData.CoverRange,
			RequiresActive: coverData.RequiresActive,
		}
	}

	if expData := common.GetComponentType[*unitprogression.ExperienceData](entity, unitprogression.ExperienceComponent); expData != nil {
		sm.Experience = &savedExperience{
			Level: expData.Level, CurrentXP: expData.CurrentXP,
			XPToNextLevel: expData.XPToNextLevel,
		}
	}

	if sgData := common.GetComponentType[*unitprogression.StatGrowthData](entity, unitprogression.StatGrowthComponent); sgData != nil {
		sm.StatGrowth = &savedStatGrowth{
			Strength: string(sgData.Strength), Dexterity: string(sgData.Dexterity),
			Magic: string(sgData.Magic), Leadership: string(sgData.Leadership),
			Armor: string(sgData.Armor), Weapon: string(sgData.Weapon),
		}
	}

	if entity.HasComponent(squadcore.LeaderComponent) {
		sm.Leader = &savedLeader{}
	}

	return sm
}

// --- Load ---

func (c *SquadChunk) Load(em *common.EntityManager, data json.RawMessage, idMap *savesystem.EntityIDMap) error {
	var chunkData savedSquadChunkData
	if err := json.Unmarshal(data, &chunkData); err != nil {
		return fmt.Errorf("failed to unmarshal squad data: %w", err)
	}

	for _, ss := range chunkData.Squads {
		// Create squad entity
		pos := savedToPosition(ss.Position)
		squadEntity := em.World.NewEntity()
		newSquadID := squadEntity.GetID()

		squadEntity.
			AddComponent(squadcore.SquadComponent, &squadcore.SquadData{
				SquadID:            newSquadID,
				Name:               ss.Name,
				IsDeployed:         ss.IsDeployed,
				GarrisonedAtNodeID: ss.GarrisonedAtNodeID, // remapped later
			})

		// Atomically add position component and register with position system
		em.RegisterEntityPosition(squadEntity, pos)

		// Restore mana and spellbook if present
		if ss.Mana != nil {
			squadEntity.AddComponent(spells.ManaComponent, &spells.ManaData{
				CurrentMana: ss.Mana.CurrentMana,
				MaxMana:     ss.Mana.MaxMana,
			})
		}
		if ss.SpellBook != nil {
			squadEntity.AddComponent(spells.SpellBookComponent, &spells.SpellBookData{
				SpellIDs: stringsToSpellIDs(ss.SpellBook.SpellIDs),
			})
		}

		idMap.Register(ss.EntityID, newSquadID)

		// Create member units
		for _, sm := range ss.Members {
			loadSquadMember(em, sm, newSquadID, idMap)
		}
	}

	return nil
}

// loadSquadMember recreates a unit and makes it a member of newSquadID.
func loadSquadMember(em *common.EntityManager, sm savedSquadMember, newSquadID ecs.EntityID, idMap *savesystem.EntityIDMap) {
	entity := loadUnit(em, sm, idMap)
	entity.AddComponent(squadcore.SquadMemberComponent, &squadcore.SquadMemberData{
		SquadID: newSquadID, // Already new ID
	})
}

// loadUnit recreates a unit entity from its saved form and registers its ID. The
// unit belongs to no squad; callers add membership. Used for squad members and
// for roster units that are not in any squad.
func loadUnit(em *common.EntityManager, sm savedSquadMember, idMap *savesystem.EntityIDMap) *ecs.Entity {
	attr := savedToAttributes(sm.Attrs)
	// Old saves: the member-level fields were the values combat used.
	if sm.AttackRange > 0 {
		attr.AttackRange = sm.AttackRange
	}
	if sm.MovementSpeed > 0 {
		attr.MovementSpeed = sm.MovementSpeed
	}

	entity := em.World.NewEntity()
	newUnitID := entity.GetID()

	entity.
		AddComponent(common.NameComponent, &common.Name{NameStr: sm.Name}).
		AddComponent(common.AttributeComponent, &attr).
		AddComponent(squadcore.GridPositionComponent, &squadcore.GridPositionData{
			AnchorRow: sm.GridPos.AnchorRow, AnchorCol: sm.GridPos.AnchorCol,
			CellWidth: sm.GridPos.Width, CellHeight: sm.GridPos.Height,
		}).
		AddComponent(squadcore.UnitRoleComponent, &squadcore.UnitRoleData{
			Role: unitdefs.UnitRole(sm.Role),
		}).
		AddComponent(squadcore.UnitTypeComponent, &squadcore.UnitTypeData{
			UnitType: sm.UnitType,
		})

	if sm.TargetRow != nil {
		entity.AddComponent(squadcore.TargetRowComponent, &squadcore.TargetRowData{
			AttackType:  unitdefs.AttackType(sm.TargetRow.AttackType),
			TargetCells: sm.TargetRow.TargetCells,
		})
	}

	if sm.Cover != nil {
		entity.AddComponent(squadcore.CoverComponent, &squadcore.CoverData{
			CoverValue: sm.Cover.CoverValue, CoverRange: sm.Cover.CoverRange,
			RequiresActive: sm.Cover.RequiresActive,
		})
	}

	if sm.Experience != nil {
		entity.AddComponent(unitprogression.ExperienceComponent, &unitprogression.ExperienceData{
			Level: sm.Experience.Level, CurrentXP: sm.Experience.CurrentXP,
			XPToNextLevel: sm.Experience.XPToNextLevel,
		})
	}

	if sm.StatGrowth != nil {
		entity.AddComponent(unitprogression.StatGrowthComponent, &unitprogression.StatGrowthData{
			Strength:   unitprogression.GrowthGrade(sm.StatGrowth.Strength),
			Dexterity:  unitprogression.GrowthGrade(sm.StatGrowth.Dexterity),
			Magic:      unitprogression.GrowthGrade(sm.StatGrowth.Magic),
			Leadership: unitprogression.GrowthGrade(sm.StatGrowth.Leadership),
			Armor:      unitprogression.GrowthGrade(sm.StatGrowth.Armor),
			Weapon:     unitprogression.GrowthGrade(sm.StatGrowth.Weapon),
		})
	}

	if sm.Leader != nil {
		entity.AddComponent(squadcore.LeaderComponent, &squadcore.LeaderData{})
	}

	idMap.Register(sm.EntityID, newUnitID)
	return entity
}

// --- RemapIDs ---

func (c *SquadChunk) RemapIDs(em *common.EntityManager, idMap *savesystem.EntityIDMap) error {
	// Remap GarrisonedAtNodeID on squad entities
	for _, result := range em.World.Query(squadcore.SquadTag) {
		squadData := common.GetComponentType[*squadcore.SquadData](result.Entity, squadcore.SquadComponent)
		if squadData != nil && squadData.GarrisonedAtNodeID != 0 {
			squadData.GarrisonedAtNodeID = idMap.Remap(squadData.GarrisonedAtNodeID)
		}
	}

	// SquadMemberData.SquadID was already set to newSquadID during Load,
	// so no remapping needed for members.
	return nil
}
