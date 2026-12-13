package behavior

import (
	"game_main/core/common"
	"game_main/mind/evaluation"
	"game_main/tactical/combat/combatstate"

	"github.com/bytearena/ecs"
)

// FactionThreatLevelManager keeps track of each faction's threat levels.
type FactionThreatLevelManager struct {
	manager  *common.EntityManager
	cache    *combatstate.CombatQueryCache
	factions map[ecs.EntityID]*FactionThreatLevel
}

func NewFactionThreatLevelManager(manager *common.EntityManager, cache *combatstate.CombatQueryCache) *FactionThreatLevelManager {
	return &FactionThreatLevelManager{
		manager:  manager,
		cache:    cache,
		factions: make(map[ecs.EntityID]*FactionThreatLevel),
	}
}

// UpdateAllFactions recomputes threat ratings for every faction currently in
// combat. Factions are discovered from the ECS on each call, so a faction created
// after this manager needs no registration and a disposed faction is dropped.
func (ftlm *FactionThreatLevelManager) UpdateAllFactions() {
	current := combatstate.GetAllFactions(ftlm.manager)

	live := make(map[ecs.EntityID]bool, len(current))
	for _, factionID := range current {
		live[factionID] = true
		if _, exists := ftlm.factions[factionID]; !exists {
			ftlm.factions[factionID] = NewFactionThreatLevel(factionID, ftlm.manager, ftlm.cache)
		}
	}
	for factionID := range ftlm.factions {
		if !live[factionID] {
			delete(ftlm.factions, factionID)
		}
	}

	for _, faction := range ftlm.factions {
		faction.UpdateThreatRatings()
	}
}

// Reset drops all tracked faction threat state. Called at combat teardown so the
// next combat starts from an empty map. Entity IDs are never recycled, so without
// this the map would otherwise accumulate one dead entry per disposed faction for
// the whole session.
func (ftlm *FactionThreatLevelManager) Reset() {
	ftlm.factions = make(map[ecs.EntityID]*FactionThreatLevel)
}

// GetSquadThreatAtRange returns the threat value for a specific squad at a given distance.
// Returns (value, true) if found, (0, false) if faction or squad not tracked.
func (ftlm *FactionThreatLevelManager) GetSquadThreatAtRange(factionID, squadID ecs.EntityID, distance int) (float64, bool) {
	faction, exists := ftlm.factions[factionID]
	if !exists || faction == nil {
		return 0, false
	}
	squad, exists := faction.squadThreatLevels[squadID]
	if !exists || squad == nil {
		return 0, false
	}
	val, exists := squad.ThreatByRange[distance]
	return val, exists
}

// GetSquadThreatLevel returns the SquadThreatLevel for a squad in a faction.
// Returns (threat, true) if found, (nil, false) otherwise.
func (ftlm *FactionThreatLevelManager) GetSquadThreatLevel(factionID, squadID ecs.EntityID) (*SquadThreatLevel, bool) {
	faction, exists := ftlm.factions[factionID]
	if !exists || faction == nil {
		return nil, false
	}
	squad, exists := faction.squadThreatLevels[squadID]
	if !exists || squad == nil {
		return nil, false
	}
	return squad, true
}

type FactionThreatLevel struct {
	manager           *common.EntityManager
	cache             *combatstate.CombatQueryCache
	factionID         ecs.EntityID
	squadThreatLevels map[ecs.EntityID]*SquadThreatLevel //Key is the squad ID. Value is the danger level
}

func NewFactionThreatLevel(factionID ecs.EntityID, manager *common.EntityManager, cache *combatstate.CombatQueryCache) *FactionThreatLevel {

	squadIDs := combatstate.GetSquadsForFaction(factionID, manager)

	ftl := &FactionThreatLevel{

		factionID:         factionID,
		squadThreatLevels: make(map[ecs.EntityID]*SquadThreatLevel, len(squadIDs)),
		manager:           manager,
		cache:             cache,
	}

	for _, ID := range squadIDs {
		ftl.squadThreatLevels[ID] = NewSquadThreatLevel(ftl.manager, ftl.cache, ID)
	}

	return ftl
}

func (ftr *FactionThreatLevel) UpdateThreatRatings() {

	squadIDs := combatstate.GetSquadsForFaction(ftr.factionID, ftr.manager)

	for _, squadID := range squadIDs {
		// Create threat level entry if squad wasn't tracked at creation time
		if _, exists := ftr.squadThreatLevels[squadID]; !exists {
			ftr.squadThreatLevels[squadID] = NewSquadThreatLevel(ftr.manager, ftr.cache, squadID)
		}
		// Update threat calculations
		ftr.squadThreatLevels[squadID].CalculateThreatLevels()
	}

}

type SquadThreatLevel struct {
	manager       *common.EntityManager
	cache         *combatstate.CombatQueryCache
	squadID       ecs.EntityID
	ThreatByRange map[int]float64 //Key is the range. Value is the danger level. How dangerous the squad is at each range
}

func NewSquadThreatLevel(manager *common.EntityManager, cache *combatstate.CombatQueryCache, squadID ecs.EntityID) *SquadThreatLevel {

	return &SquadThreatLevel{
		manager: manager,
		cache:   cache,
		squadID: squadID,
	}
}

// CalculateThreatLevels computes threat ratings for the squad.
// Uses shared power calculation from evaluation package for ThreatByRange.
func (stl *SquadThreatLevel) CalculateThreatLevels() {
	// Use shared power calculation for ThreatByRange
	config := evaluation.GetPowerConfigByProfile("Balanced")
	stl.ThreatByRange = evaluation.CalculateSquadPowerByRange(stl.squadID, stl.manager, config)
}
