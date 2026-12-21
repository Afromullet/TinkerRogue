package effects

import (
	"game_main/core/common"
	"log"

	"github.com/bytearena/ecs"
)

// ApplyEffect adds an effect to an entity, immediately modifying the target stat.
// Creates the ActiveEffectsComponent if it doesn't exist on the entity.
func ApplyEffect(entityID ecs.EntityID, effect ActiveEffect, manager *common.EntityManager) {
	entity := manager.FindEntityByID(entityID)
	if entity == nil {
		return
	}

	attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent)
	if attr == nil {
		return
	}

	// Skip dead units
	if attr.CurrentHealth <= 0 {
		return
	}

	// Apply the stat modifier immediately and remember what it actually changed
	effect.Applied = applyModifierToStat(attr, effect.Stat, effect.Modifier)

	// Get or create the effects component
	var effectsData *ActiveEffectsData
	if entity.HasComponent(ActiveEffectsComponent) {
		effectsData = common.GetComponentType[*ActiveEffectsData](entity, ActiveEffectsComponent)
	} else {
		effectsData = &ActiveEffectsData{}
		entity.AddComponent(ActiveEffectsComponent, effectsData)
	}

	effectsData.Effects = append(effectsData.Effects, effect)

	log.Printf("[EFFECT] applied %s to entity %d: %+d to stat %d (%d turns)",
		effect.Name, entityID, effect.Modifier, effect.Stat, effect.RemainingTurns)
}

// applyEffectToUnits applies an effect to a list of unit entity IDs.
func applyEffectToUnits(unitIDs []ecs.EntityID, effect ActiveEffect, manager *common.EntityManager) {
	for _, unitID := range unitIDs {
		ApplyEffect(unitID, effect, manager)
	}
}

// ApplyStatModifiers parses each modifier, constructs an ActiveEffect, and
// applies it to every unit in unitIDs. Modifiers with an unrecognised stat
// name are logged to stdlib log and skipped. Returns the number of effects
// successfully applied.
//
// name     — display name copied into ActiveEffect.Name (e.g. spell or artifact name)
// source   — EffectSource tag for filtering/removal
// duration — RemainingTurns; -1 = permanent (used by equipment/artifact effects)
func ApplyStatModifiers(
	unitIDs []ecs.EntityID,
	name string,
	mods []StatModifier,
	source EffectSource,
	duration int,
	manager *common.EntityManager,
) int {
	applied := 0
	for _, mod := range mods {
		statType, err := ParseStatType(mod.Stat)
		if err != nil {
			log.Printf("[EFFECT] WARNING: %q has invalid stat modifier: %v", name, err)
			continue
		}
		effect := ActiveEffect{
			Name:           name,
			Source:         source,
			Stat:           statType,
			Modifier:       mod.Modifier,
			RemainingTurns: duration,
		}
		applyEffectToUnits(unitIDs, effect, manager)
		applied++
	}
	return applied
}

// TickEffects decrements duration on all effects for an entity.
// When an effect expires (RemainingTurns reaches 0), it reverses the stat modifier
// and removes the effect. Permanent effects (RemainingTurns == -1) are skipped.
func TickEffects(entityID ecs.EntityID, manager *common.EntityManager) {
	entity := manager.FindEntityByID(entityID)
	if entity == nil {
		return
	}

	if !entity.HasComponent(ActiveEffectsComponent) {
		return
	}

	effectsData := common.GetComponentType[*ActiveEffectsData](entity, ActiveEffectsComponent)
	if effectsData == nil || len(effectsData.Effects) == 0 {
		return
	}

	attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent)
	if attr == nil {
		return
	}

	// Filter in-place: keep non-expired effects
	kept := effectsData.Effects[:0]
	for i := range effectsData.Effects {
		e := &effectsData.Effects[i]

		// Permanent effects never tick
		if e.RemainingTurns == -1 {
			kept = append(kept, *e)
			continue
		}

		e.RemainingTurns--
		if e.RemainingTurns <= 0 {
			// Effect expired — reverse the modifier
			reverseAppliedFromStat(attr, e.Stat, e.Applied)
			log.Printf("[EFFECT] expired %s on entity %d", e.Name, entityID)
		} else {
			kept = append(kept, *e)
		}
	}
	effectsData.Effects = kept
}

// TickEffectsForUnits ticks effects for a list of unit entity IDs.
// Callers provide the unit IDs (e.g., from squads.GetUnitIDsInSquad).
func TickEffectsForUnits(unitIDs []ecs.EntityID, manager *common.EntityManager) {
	for _, unitID := range unitIDs {
		TickEffects(unitID, manager)
	}
}

// RemoveAllEffects removes all effects from an entity, reversing all stat modifiers.
func RemoveAllEffects(entityID ecs.EntityID, manager *common.EntityManager) {
	entity := manager.FindEntityByID(entityID)
	if entity == nil {
		return
	}

	if !entity.HasComponent(ActiveEffectsComponent) {
		return
	}

	effectsData := common.GetComponentType[*ActiveEffectsData](entity, ActiveEffectsComponent)
	if effectsData == nil {
		return
	}

	attr := common.GetComponentType[*common.Attributes](entity, common.AttributeComponent)
	if attr == nil {
		return
	}

	for _, e := range effectsData.Effects {
		reverseAppliedFromStat(attr, e.Stat, e.Applied)
	}
	effectsData.Effects = nil
}

// RemoveAllEffectsInWorld removes every active effect from every entity that has
// any, restoring the stats they changed. Effects exist only during combat, so
// combat teardown calls this: no unit can leave a battle with a modified stat,
// whatever faction it was in and however it left. Returns the number of entities
// cleaned.
func RemoveAllEffectsInWorld(manager *common.EntityManager) int {
	cleaned := 0
	for _, result := range manager.World.Query(activeEffectsTag) {
		data := common.GetComponentType[*ActiveEffectsData](result.Entity, ActiveEffectsComponent)
		if data == nil || len(data.Effects) == 0 {
			continue
		}
		RemoveAllEffects(result.Entity.GetID(), manager)
		cleaned++
	}
	return cleaned
}

// statField returns a pointer to the Attributes field for a stat, or nil.
func statField(attr *common.Attributes, stat StatType) *int {
	switch stat {
	case StatStrength:
		return &attr.Strength
	case StatDexterity:
		return &attr.Dexterity
	case StatMagic:
		return &attr.Magic
	case StatLeadership:
		return &attr.Leadership
	case StatArmor:
		return &attr.Armor
	case StatWeapon:
		return &attr.Weapon
	case StatMovementSpeed:
		return &attr.MovementSpeed
	case StatAttackRange:
		return &attr.AttackRange
	}
	return nil
}

// applyModifierToStat adds a modifier to a stat, never taking it below 0, and
// returns the change it actually made.
func applyModifierToStat(attr *common.Attributes, stat StatType, modifier int) int {
	field := statField(attr, stat)
	if field == nil {
		return 0
	}
	before := *field
	*field = max(0, before+modifier)
	return *field - before
}

// reverseAppliedFromStat undoes a change that applyModifierToStat reported. It
// subtracts exactly that amount with no clamp, which is what makes apply and
// remove cancel out even when several effects overlap on one stat.
func reverseAppliedFromStat(attr *common.Attributes, stat StatType, applied int) {
	if field := statField(attr, stat); field != nil {
		*field -= applied
	}
}
