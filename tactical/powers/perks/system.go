package perks

import (
	"fmt"
	"game_main/core/common"
	"game_main/tactical/powers/powercore"

	"github.com/bytearena/ecs"
)

// MaxPerkSlots is the maximum number of perks a squad can equip.
const MaxPerkSlots = 3

// EquipPerk adds a perk to a squad's perk slots.
// Returns an error if the perk is already equipped, the slots are full,
// or the perk is exclusive with an already-equipped perk.
//
// This enforces the slot rules only. Whether the squad's owner has unlocked the
// perk is checked by progression.EquipPerk, which is what game code calls for a
// squad that belongs to someone.
func EquipPerk(squadID ecs.EntityID, perkID PerkID, manager *common.EntityManager) error {
	def := GetPerkDefinition(perkID)
	if def == nil {
		return fmt.Errorf("perk %q not found in registry", perkID)
	}

	entity := manager.FindEntityByID(squadID)
	if entity == nil {
		return fmt.Errorf("squad %d not found", squadID)
	}

	slotData := common.GetComponentType[*PerkSlotData](entity, PerkSlotComponent)
	if slotData == nil {
		// Squad doesn't have a PerkSlotComponent yet; add one
		slotData = &PerkSlotData{PerkIDs: []PerkID{}}
		entity.AddComponent(PerkSlotComponent, slotData)
	}

	// Check if already equipped
	for _, id := range slotData.PerkIDs {
		if id == perkID {
			return fmt.Errorf("perk %q already equipped", perkID)
		}
	}

	// Check slot capacity
	if len(slotData.PerkIDs) >= MaxPerkSlots {
		return fmt.Errorf("all %d perk slots are full", MaxPerkSlots)
	}

	// Check mutual exclusivity
	for _, equippedID := range slotData.PerkIDs {
		for _, exID := range def.ExclusiveWith {
			if equippedID == exID {
				return fmt.Errorf("perk %q is exclusive with already-equipped perk %q", perkID, exID)
			}
		}
	}

	slotData.PerkIDs = append(slotData.PerkIDs, perkID)
	return nil
}

// UnequipPerk removes a perk from a squad's perk slot.
func UnequipPerk(squadID ecs.EntityID, perkID PerkID, manager *common.EntityManager) error {
	slotData := common.GetComponentTypeByID[*PerkSlotData](manager, squadID, PerkSlotComponent)
	if slotData == nil {
		return fmt.Errorf("squad %d has no perks equipped", squadID)
	}

	for i, id := range slotData.PerkIDs {
		if id == perkID {
			slotData.PerkIDs = append(slotData.PerkIDs[:i], slotData.PerkIDs[i+1:]...)
			return nil
		}
	}

	return fmt.Errorf("perk %q not equipped on squad %d", perkID, squadID)
}

// InitializeRoundState creates a fresh PerkRoundState on a squad entity for a new combat.
// Should be called during combat initialization for each squad that has perks.
func InitializeRoundState(squadID ecs.EntityID, manager *common.EntityManager) {
	entity := manager.FindEntityByID(squadID)
	if entity == nil {
		return
	}

	state := &PerkRoundState{}
	entity.AddComponent(PerkRoundStateComponent, state)
}

// CleanupRoundState removes the PerkRoundState from a squad entity after combat.
func CleanupRoundState(squadID ecs.EntityID, manager *common.EntityManager) {
	entity := manager.FindEntityByID(squadID)
	if entity == nil {
		return
	}
	entity.RemoveComponent(PerkRoundStateComponent)
}

// InitializePerkRoundStatesForFaction initializes PerkRoundState for all squads in a faction.
func InitializePerkRoundStatesForFaction(factionSquadIDs []ecs.EntityID, manager *common.EntityManager) {
	for _, squadID := range factionSquadIDs {
		if HasAnyPerks(squadID, manager) {
			InitializeRoundState(squadID, manager)
		}
	}
}

// HasAnyPerks returns true if the squad has any perks equipped.
func HasAnyPerks(squadID ecs.EntityID, manager *common.EntityManager) bool {
	slotData := common.GetComponentTypeByID[*PerkSlotData](manager, squadID, PerkSlotComponent)
	return slotData != nil && len(slotData.PerkIDs) > 0
}

// ResetPerkRoundStateTurn starts a new turn for a squad's perk state. It snapshots
// the previous turn's shared tracking, clears that tracking, and clears the
// per-perk turn state (PerkState). Called before the TurnStart hooks, which then
// set up whatever state the new turn needs. Per-battle state (PerkBattleState)
// is preserved.
func ResetPerkRoundStateTurn(s *PerkRoundState) {
	// Snapshot previous turn state for Counterpunch/Deadshot before clearing
	s.WasAttackedLastTurn = s.WasAttackedThisTurn
	s.DidNotAttackLastTurn = !s.AttackedThisTurn
	s.WasIdleLastTurn = !s.MovedThisTurn && !s.AttackedThisTurn

	s.MovedThisTurn = false
	s.AttackedThisTurn = false
	s.WasAttackedThisTurn = false

	s.PerkState = nil
}

// ========================================
// HOOK RUNNER FUNCTIONS
// ========================================

// RunTurnStartHooks runs turn-start hooks for a squad. The logger is threaded
// through HookContext so perks can log activations via ctx.LogPerk.
func RunTurnStartHooks(squadID ecs.EntityID, roundNumber int,
	roundState *PerkRoundState, manager *common.EntityManager, logger powercore.PowerLogger) {
	if roundState == nil {
		return
	}
	ctx := &HookContext{
		PowerContext: powercore.PowerContext{Manager: manager, RoundNumber: roundNumber, Logger: logger},
		SquadID:      squadID,
		RoundState:   roundState,
	}
	forEachPerkBehavior(squadID, manager, func(behavior PerkBehavior) bool {
		behavior.TurnStart(ctx)
		return true
	})
}
