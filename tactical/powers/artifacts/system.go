package artifacts

import (
	"fmt"
	"game_main/core/common"
	"game_main/tactical/powers/effects"
	"game_main/tactical/squads/squadcore"
	"game_main/templates"

	"github.com/bytearena/ecs"
)

// defaultMaxArtifactSlots returns the configured default slot count for a
// commander's equipment. Used when an EquipmentData is created without an
// explicit MaxSlots value, and as a fall-back for older save files that lack
// the field.
func defaultMaxArtifactSlots() int {
	return templates.GameConfig.Player.Limits.MaxArtifactsPerCommander
}

// --- ArtifactInventoryData mutation functions ---

// AddArtifactToInventory adds one copy of an artifact to the inventory.
// Multiple copies of the same artifact are allowed.
func AddArtifactToInventory(inv *ArtifactInventoryData, artifactID string) error {
	if !CanAddArtifact(inv) {
		return fmt.Errorf("inventory full (%d/%d)", totalInstanceCount(inv), inv.MaxArtifacts)
	}
	inv.Owned[artifactID]++
	return nil
}

// RemoveArtifactFromInventory removes one copy of an artifact. A copy that a
// squad is carrying cannot be removed; unequip it first.
func RemoveArtifactFromInventory(inv *ArtifactInventoryData, artifactID string, manager *common.EntityManager) error {
	if inv.Owned[artifactID] == 0 {
		return fmt.Errorf("artifact %q not in inventory", artifactID)
	}
	if !IsArtifactAvailable(inv, artifactID, manager) {
		return fmt.Errorf("artifact %q has no unequipped copies, unequip first", artifactID)
	}
	inv.Owned[artifactID]--
	if inv.Owned[artifactID] == 0 {
		delete(inv.Owned, artifactID)
	}
	return nil
}

// EquipArtifact equips an artifact on a squad. The player must own a copy that no
// squad is carrying, and the squad must have a free slot and not already carry
// this artifact. Equipping is one write: the artifact ID goes on the squad.
func EquipArtifact(playerID, squadID ecs.EntityID, artifactID string, manager *common.EntityManager) error {
	def := templates.GetArtifactDefinition(artifactID)
	if def == nil {
		return fmt.Errorf("artifact %q not found in registry", artifactID)
	}

	inventory := GetPlayerArtifactInventory(playerID, manager)
	if inventory == nil {
		return fmt.Errorf("player %d has no artifact inventory", playerID)
	}
	if !OwnsArtifact(inventory, artifactID) {
		return fmt.Errorf("player does not own artifact %q", artifactID)
	}
	if !IsArtifactAvailable(inventory, artifactID, manager) {
		return fmt.Errorf("artifact %q is already equipped on another squad", artifactID)
	}

	entity := manager.FindEntityByID(squadID)
	if entity == nil {
		return fmt.Errorf("squad %d not found", squadID)
	}

	// Get or create equipment component
	var data *EquipmentData
	if entity.HasComponent(EquipmentComponent) {
		data = common.GetComponentType[*EquipmentData](entity, EquipmentComponent)
	} else {
		data = &EquipmentData{MaxSlots: defaultMaxArtifactSlots()}
		entity.AddComponent(EquipmentComponent, data)
	}

	// Check slot availability. MaxSlots == 0 means an older component (or save)
	// that pre-dates the field; backfill from config so the limit is enforced.
	if data.MaxSlots == 0 {
		data.MaxSlots = defaultMaxArtifactSlots()
	}
	if len(data.EquippedArtifacts) >= data.MaxSlots {
		return fmt.Errorf("all %d artifact slots are occupied", data.MaxSlots)
	}

	// Check not already equipped on this squad
	for _, equipped := range data.EquippedArtifacts {
		if equipped == artifactID {
			return fmt.Errorf("artifact %q is already equipped on this squad", artifactID)
		}
	}

	data.EquippedArtifacts = append(data.EquippedArtifacts, artifactID)
	return nil
}

// UnequipArtifact takes an artifact off a squad. The copy is then available
// again, because availability is counted from what squads carry.
func UnequipArtifact(squadID ecs.EntityID, artifactID string, manager *common.EntityManager) error {
	data := GetEquipmentData(squadID, manager)
	if data == nil {
		return fmt.Errorf("squad %d has no equipment component", squadID)
	}

	for i, equipped := range data.EquippedArtifacts {
		if equipped == artifactID {
			data.EquippedArtifacts = append(data.EquippedArtifacts[:i], data.EquippedArtifacts[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("artifact %q is not equipped on squad %d", artifactID, squadID)
}

// ApplyArtifactStatEffects applies permanent stat effects from all equipped
// artifacts (of any tier) to all units in the given squads. Called at battle
// start by CombatService.InitializeCombat, before turn initialization.
//
// Inverse: there is no artifact-specific remove. Cleanup happens at battle
// exit via CombatService.cleanupEffects, which calls
// effects.RemoveAllEffectsInWorld. That removes ALL active effects (artifacts +
// spells) uniformly — both layers attach as ActiveEffect entries on the unit,
// so a single bulk-remove is the correct inverse.
func ApplyArtifactStatEffects(squadIDs []ecs.EntityID, manager *common.EntityManager) {
	for _, squadID := range squadIDs {
		defs := GetArtifactDefinitions(squadID, manager)
		if len(defs) == 0 {
			continue
		}

		unitIDs := squadcore.GetUnitIDsInSquad(squadID, manager)
		if len(unitIDs) == 0 {
			continue
		}

		for _, def := range defs {
			mods := make([]effects.StatModifier, len(def.StatModifiers))
			for i, m := range def.StatModifiers {
				mods[i] = effects.StatModifier{Stat: m.Stat, Modifier: m.Modifier}
			}
			effects.ApplyStatModifiers(unitIDs, def.Name, mods, effects.SourceItem, -1, manager)
		}
	}
}
