// Package framework provides UI framework infrastructure including query services
package framework

import (
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// GUIQueries provides centralized ECS query functions for all UI modes.
// This eliminates query duplication and provides a consistent query interface.
//
// Squad queries are served by the package-level views in squadcore (initialized
// during subsystem registration), so no per-instance squad cache is required.
type GUIQueries struct {
	ECSManager     *common.EntityManager
	factionManager *combatstate.CombatFactionManager

	CombatCache *combatstate.CombatQueryCache
}

// NewGUIQueries creates a new query service
func NewGUIQueries(ecsManager *common.EntityManager) *GUIQueries {
	combatCache := combatstate.NewCombatQueryCache(ecsManager)

	return &GUIQueries{
		ECSManager:     ecsManager,
		factionManager: combatstate.NewCombatFactionManager(ecsManager, combatCache),
		CombatCache:    combatCache,
	}
}

// ===== FACTION QUERIES =====

// FactionInfo encapsulates all faction data needed by UI
type FactionInfo struct {
	ID                 ecs.EntityID
	Name               string
	IsPlayerControlled bool
	CurrentMana        int
	MaxMana            int
	SquadIDs           []ecs.EntityID
	AliveSquadCount    int
}

// GetFactionInfo returns complete faction information for UI display
func (gq *GUIQueries) GetFactionInfo(factionID ecs.EntityID) *FactionInfo {
	// Use cached query (100-500x faster than full World.Query)
	factionData := gq.CombatCache.FindFactionDataByID(factionID)
	if factionData == nil {
		return nil
	}

	// Use stored faction manager for additional data
	currentMana, maxMana := gq.factionManager.GetFactionMana(factionID)
	squadIDs := combatstate.GetSquadsForFaction(factionID, gq.ECSManager)
	aliveCount := len(combatstate.GetActiveSquadsForFaction(factionID, gq.ECSManager))

	return &FactionInfo{
		ID:                 factionID,
		Name:               factionData.Name,
		IsPlayerControlled: factionData.IsPlayerControlled,
		CurrentMana:        currentMana,
		MaxMana:            maxMana,
		SquadIDs:           squadIDs,
		AliveSquadCount:    aliveCount,
	}
}

// ===== SQUAD QUERIES =====

// SquadInfo encapsulates all squad data needed by UI
type SquadInfo struct {
	ID                ecs.EntityID
	Name              string
	UnitIDs           []ecs.EntityID
	AliveUnits        int
	TotalUnits        int
	CurrentHP         int
	MaxHP             int
	Position          *coords.LogicalPosition
	FactionID         ecs.EntityID
	IsDestroyed       bool
	HasActed          bool
	HasMoved          bool
	MovementRemaining int
}

// GetSquadInfo builds squad information for UI display from the ECS.
// Returns nil if the squad does not exist.
func (gq *GUIQueries) GetSquadInfo(squadID ecs.EntityID) *SquadInfo {
	manager := gq.ECSManager

	queryResult := manager.World.GetEntityByID(squadID)
	if queryResult == nil {
		return nil
	}
	squadEntity := queryResult.Entity

	squadData := common.GetComponentType[*squadcore.SquadData](squadEntity, squadcore.SquadComponent)
	if squadData == nil {
		return nil
	}

	unitIDs := squadcore.GetUnitIDsInSquad(squadID, manager)

	aliveUnits := 0
	totalHP := 0
	maxHP := 0
	for _, unitID := range unitIDs {
		attrs := common.GetComponentTypeByID[*common.Attributes](manager, unitID, common.AttributeComponent)
		if attrs != nil {
			if attrs.CanAct {
				aliveUnits++
			}
			totalHP += attrs.CurrentHealth
			maxHP += attrs.GetMaxHealth()
		}
	}

	var position *coords.LogicalPosition
	if squadPos := common.GetComponentType[*coords.LogicalPosition](squadEntity, common.PositionComponent); squadPos != nil {
		pos := *squadPos
		position = &pos
	}

	var factionID ecs.EntityID
	if combatFaction := common.GetComponentType[*combatstate.CombatFactionData](squadEntity, combatstate.FactionMembershipComponent); combatFaction != nil {
		factionID = combatFaction.FactionID
	}

	hasActed := false
	hasMoved := false
	movementRemaining := 0
	if actionState := gq.CombatCache.FindActionStateBySquadID(squadID); actionState != nil {
		hasActed = actionState.HasActed
		hasMoved = actionState.HasMoved
		movementRemaining = actionState.MovementRemaining
	}

	return &SquadInfo{
		ID:                squadID,
		Name:              squadData.Name,
		UnitIDs:           unitIDs,
		AliveUnits:        aliveUnits,
		TotalUnits:        len(unitIDs),
		CurrentHP:         totalHP,
		MaxHP:             maxHP,
		Position:          position,
		FactionID:         factionID,
		IsDestroyed:       aliveUnits == 0,
		HasActed:          hasActed,
		HasMoved:          hasMoved,
		MovementRemaining: movementRemaining,
	}
}

// ===== COMBAT QUERIES =====

// GetEnemySquadsForEncounter returns all squads not in the given faction that belong to the specified encounter.
// This filters by encounterID to avoid affecting squads from other encounters.
func (gq *GUIQueries) GetEnemySquadsForEncounter(currentFactionID ecs.EntityID, encounterID ecs.EntityID) []ecs.EntityID {
	enemySquads := []ecs.EntityID{}

	// Get factions for this encounter only
	encounterFactions := gq.GetFactionsForEncounter(encounterID)
	for _, factionID := range encounterFactions {
		if factionID != currentFactionID {
			enemySquads = append(enemySquads, combatstate.GetActiveSquadsForFaction(factionID, gq.ECSManager)...)
		}
	}

	return enemySquads
}

// GetFactionsForEncounter returns all faction IDs belonging to a specific encounter
func (gq *GUIQueries) GetFactionsForEncounter(encounterID ecs.EntityID) []ecs.EntityID {
	return combatstate.GetFactionsForEncounter(encounterID)
}

// GetAllFactions returns all faction IDs
func (gq *GUIQueries) GetAllFactions() []ecs.EntityID {
	return combatstate.GetAllFactions(gq.ECSManager)
}

// ===== ENCOUNTER-SCOPED FACTION QUERIES =====

// GetPlayerFactionForEncounter finds the player-controlled faction in an encounter.
func (gq *GUIQueries) GetPlayerFactionForEncounter(encounterID ecs.EntityID) ecs.EntityID {
	factions := gq.GetFactionsForEncounter(encounterID)
	for _, factionID := range factions {
		factionData := gq.CombatCache.FindFactionDataByID(factionID)
		if factionData != nil && factionData.IsPlayerControlled {
			return factionID
		}
	}
	return 0
}

// IsEnemySquadInEncounter checks if a squad belongs to an enemy faction in the given encounter.
func (gq *GUIQueries) IsEnemySquadInEncounter(squadID, encounterID ecs.EntityID) bool {
	squadInfo := gq.GetSquadInfo(squadID)
	if squadInfo == nil {
		return false
	}
	playerFactionID := gq.GetPlayerFactionForEncounter(encounterID)
	if playerFactionID == 0 {
		return false
	}
	return squadInfo.FactionID != playerFactionID
}
