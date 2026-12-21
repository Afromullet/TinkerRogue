package spells

import (
	"game_main/core/common"
	"game_main/tactical/commander"
	"game_main/tactical/powers/progression"
	"game_main/tactical/squads/squadcore"
	"game_main/templates"

	"github.com/bytearena/ecs"
)

// GetManaData returns the ManaData for an entity, or nil if not found.
func GetManaData(entityID ecs.EntityID, manager *common.EntityManager) *ManaData {
	return common.GetComponentTypeByID[*ManaData](manager, entityID, ManaComponent)
}

// HasEnoughMana checks if an entity has enough mana to cast the given spell.
func HasEnoughMana(entityID ecs.EntityID, spellID templates.SpellID, manager *common.EntityManager) bool {
	mana := GetManaData(entityID, manager)
	if mana == nil {
		return false
	}
	spell := templates.GetSpellDefinition(spellID)
	if spell == nil {
		return false
	}
	return mana.CurrentMana >= spell.ManaCost
}

// GetSquadSpellIDs returns the spells a squad can cast right now. Nothing stores
// this list: it is the spells of the squad leader's unit type, limited to the ones
// the squad's commander has unlocked. A newly unlocked spell, a new leader or a
// newly formed squad is therefore reflected immediately.
//
// A squad with no owning commander, or whose commander has no progression (enemy
// squads, test fixtures), can cast all of its leader's spells.
func GetSquadSpellIDs(squadID ecs.EntityID, manager *common.EntityManager) []templates.SpellID {
	leaderID := squadcore.GetLeaderID(squadID, manager)
	if leaderID == 0 {
		return nil
	}
	leaderUnitType := squadcore.GetUnitType(leaderID, manager)
	if leaderUnitType == "" {
		return nil
	}
	spellIDs := templates.GetSpellsForUnitType(leaderUnitType)
	if len(spellIDs) == 0 {
		return nil
	}

	commanderID := commander.FindCommanderForSquad(squadID, manager)
	if commanderID == 0 || progression.GetProgression(commanderID, manager) == nil {
		return append([]templates.SpellID(nil), spellIDs...)
	}
	unlocked := make([]templates.SpellID, 0, len(spellIDs))
	for _, id := range spellIDs {
		if progression.IsSpellUnlocked(commanderID, id, manager) {
			unlocked = append(unlocked, id)
		}
	}
	return unlocked
}

// CanSquadCastSpell reports whether a spell is among the ones the squad can cast.
func CanSquadCastSpell(squadID ecs.EntityID, spellID templates.SpellID, manager *common.EntityManager) bool {
	for _, id := range GetSquadSpellIDs(squadID, manager) {
		if id == spellID {
			return true
		}
	}
	return false
}

// GetAllSpells returns the definitions of the spells a squad can cast (regardless of mana).
func GetAllSpells(squadID ecs.EntityID, manager *common.EntityManager) []*templates.SpellDefinition {
	var result []*templates.SpellDefinition
	for _, id := range GetSquadSpellIDs(squadID, manager) {
		if spell := templates.GetSpellDefinition(id); spell != nil {
			result = append(result, spell)
		}
	}
	return result
}
