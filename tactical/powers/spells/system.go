package spells

import (
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatdisposal"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/powers/effects"
	"game_main/tactical/squads/squadcore"
	"game_main/templates"
	"log"

	"github.com/bytearena/ecs"
)

// GiveSquadMana gives a squad a mana pool. A squad that already has one keeps it.
func GiveSquadMana(squadID ecs.EntityID, manager *common.EntityManager, startingMana, maxMana int) {
	entity := manager.FindEntityByID(squadID)
	if entity == nil || entity.HasComponent(ManaComponent) {
		return
	}
	entity.AddComponent(ManaComponent, &ManaData{
		CurrentMana: startingMana,
		MaxMana:     maxMana,
	})
}

// EnsureSquadMana gives a squad the configured starting mana pool if it can cast
// spells and has no pool yet. Squads get one when they are created and when they
// enter combat, so a squad formed or given a casting leader later is covered.
// Mana persists across battles; an existing pool is never touched.
func EnsureSquadMana(squadID ecs.EntityID, manager *common.EntityManager) {
	if len(GetSquadSpellIDs(squadID, manager)) == 0 {
		return
	}
	cfg := templates.GameConfig.Commander
	GiveSquadMana(squadID, manager, cfg.StartingMana, cfg.MaxMana)
}

// ExecuteSpellCast is the one way a spell is cast. It enforces every casting rule
// itself, so any caller (the combat screen, the AI, a test) gets the same game:
//
//   - combat is active and it is the caster's faction's turn
//   - the caster has not used its action this turn
//   - the spell exists, is in the caster's spellbook, and the caster has the mana
//   - the targets are on the right side: damage and debuff spells affect enemy
//     squads, buff spells affect friendly squads
//
// For an area spell the affected squads are found here from the spell's shape,
// target.Position and target.Direction. A cast that would affect no valid squad
// fails and costs nothing. On success the mana is spent, the effect is applied
// and the caster's action for the turn is used.
//
// Design decision: spells intentionally bypass perk hooks. Perks modify the
// physical combat pipeline (attack/counter/cover); spells operate in a separate
// mana-gated power layer. This matches the four-layer power system design where
// each layer turns a distinct knob. If spell-perk interaction is desired in the
// future, add an OnSpellCast hook point (see PERKS_AND_HOOKS_COMBINED_ANALYSIS.md
// Tier 3 recommendations).
func ExecuteSpellCast(
	casterSquadID ecs.EntityID,
	spellID templates.SpellID,
	target SpellTarget,
	manager *common.EntityManager,
) *SpellCastResult {
	result := &SpellCastResult{}
	fail := func(format string, args ...any) *SpellCastResult {
		result.ErrorReason = fmt.Sprintf(format, args...)
		return result
	}

	if !combatstate.IsCombatActive(manager) {
		return fail("no active combat")
	}

	spell := templates.GetSpellDefinition(spellID)
	if spell == nil {
		return fail("unknown spell: %s", spellID)
	}

	casterFaction := combatstate.GetSquadFaction(casterSquadID, manager)
	if casterFaction == 0 {
		return fail("caster is not in combat")
	}
	if combatstate.GetCurrentFaction(manager) != casterFaction {
		return fail("it is not the caster's turn")
	}
	if !combatstate.CanSquadAct(casterSquadID, manager) {
		return fail("squad has already acted this turn")
	}

	mana := GetManaData(casterSquadID, manager)
	if mana == nil {
		return fail("caster has no mana component")
	}
	if mana.CurrentMana < spell.ManaCost {
		return fail("insufficient mana: have %d, need %d", mana.CurrentMana, spell.ManaCost)
	}
	if !CanSquadCastSpell(casterSquadID, spellID, manager) {
		return fail("squad cannot cast %s (not a spell of its leader, or not unlocked)", spellID)
	}

	targetSquadIDs, tiles, err := resolveSpellTargets(spell, casterFaction, target, manager)
	if err != nil {
		return fail("%v", err)
	}
	result.AffectedTiles = tiles

	// Everything is valid: pay, apply, and use the caster's action.
	mana.CurrentMana -= spell.ManaCost

	switch spell.EffectType {
	case templates.EffectDamage:
		applyDamageSpell(spell, targetSquadIDs, result, manager)
	case templates.EffectBuff, templates.EffectDebuff:
		applyBuffDebuffSpell(spell, targetSquadIDs, result, manager)
	}

	combatstate.MarkSquadAsActed(casterSquadID, manager)

	result.Success = true
	return result
}

// TargetsFriendly reports whether a spell affects the caster's own side. Buffs
// do; damage and debuffs affect the enemy.
func TargetsFriendly(spell *templates.SpellDefinition) bool {
	return spell.EffectType == templates.EffectBuff
}

// isValidSpellTarget reports whether a squad is a living squad in combat on the
// side the spell affects.
func isValidSpellTarget(spell *templates.SpellDefinition, casterFaction, squadID ecs.EntityID, manager *common.EntityManager) bool {
	faction := combatstate.GetSquadFaction(squadID, manager)
	if faction == 0 || squadcore.IsSquadDestroyed(squadID, manager) {
		return false
	}
	return (faction == casterFaction) == TargetsFriendly(spell)
}

// resolveSpellTargets turns a SpellTarget into the squads the spell affects. For
// an area spell it also returns the tiles covered. Squads are returned in tile
// order (area) so the result does not depend on map iteration order.
func resolveSpellTargets(
	spell *templates.SpellDefinition,
	casterFaction ecs.EntityID,
	target SpellTarget,
	manager *common.EntityManager,
) ([]ecs.EntityID, []coords.LogicalPosition, error) {
	if spell.IsSingleTarget() {
		if !isValidSpellTarget(spell, casterFaction, target.SquadID, manager) {
			side := "an enemy"
			if TargetsFriendly(spell) {
				side = "a friendly"
			}
			return nil, nil, fmt.Errorf("%s must target %s squad", spell.Name, side)
		}
		return []ecs.EntityID{target.SquadID}, nil, nil
	}

	tiles := AreaTiles(spell.Shape, target.Position, target.Direction)
	var squadIDs []ecs.EntityID
	seen := make(map[ecs.EntityID]bool)
	for _, tile := range tiles {
		squadID := combatstate.GetSquadAtPosition(tile, manager)
		if squadID == 0 || seen[squadID] || !isValidSpellTarget(spell, casterFaction, squadID, manager) {
			continue
		}
		seen[squadID] = true
		squadIDs = append(squadIDs, squadID)
	}
	if len(squadIDs) == 0 {
		return nil, tiles, fmt.Errorf("no valid targets in the area")
	}
	return squadIDs, tiles, nil
}

// applyDamageSpell applies damage to all units in target squads.
func applyDamageSpell(
	spell *templates.SpellDefinition,
	targetSquadIDs []ecs.EntityID,
	result *SpellCastResult,
	manager *common.EntityManager,
) {
	for _, squadID := range targetSquadIDs {
		unitIDs := squadcore.GetUnitIDsInSquad(squadID, manager)
		squadDamaged := false

		for _, unitID := range unitIDs {
			unitEntity := manager.FindEntityByID(unitID)
			if unitEntity == nil {
				continue
			}

			attr := common.GetComponentType[*common.Attributes](unitEntity, common.AttributeComponent)
			if attr == nil || attr.CurrentHealth <= 0 {
				continue
			}

			// Calculate damage: spell damage minus unit's magic defense, minimum 1
			defense := attr.GetMagicDefense()
			damage := spell.Damage - defense
			if damage < 1 {
				damage = 1
			}

			attr.CurrentHealth -= damage
			if attr.CurrentHealth < 0 {
				attr.CurrentHealth = 0
			}

			result.TotalDamageDealt += damage
			squadDamaged = true
		}

		if squadDamaged {
			result.AffectedSquadIDs = append(result.AffectedSquadIDs, squadID)
		}

		// Same casualty step as attacks: a destroyed squad leaves the map, and
		// units killed in a surviving squad are disposed now rather than lingering
		// until the squad is next attacked.
		if combatdisposal.ResolveSquadCasualties(squadID, manager) {
			result.SquadsDestroyed = append(result.SquadsDestroyed, squadID)
		}
	}

	log.Printf("[SPELL] %s dealt %d total damage to %d squads (%d destroyed)",
		spell.Name, result.TotalDamageDealt, len(result.AffectedSquadIDs), len(result.SquadsDestroyed))
}

// applyBuffDebuffSpell applies stat modifiers to all units in target squads.
func applyBuffDebuffSpell(
	spell *templates.SpellDefinition,
	targetSquadIDs []ecs.EntityID,
	result *SpellCastResult,
	manager *common.EntityManager,
) {
	mods := make([]effects.StatModifier, len(spell.StatModifiers))
	for i, m := range spell.StatModifiers {
		mods[i] = effects.StatModifier{Stat: m.Stat, Modifier: m.Modifier}
	}

	effectsApplied := 0
	for _, squadID := range targetSquadIDs {
		unitIDs := squadcore.GetUnitIDsInSquad(squadID, manager)
		effectsApplied += effects.ApplyStatModifiers(
			unitIDs, spell.Name, mods, effects.SourceSpell, spell.Duration, manager,
		)
		result.AffectedSquadIDs = append(result.AffectedSquadIDs, squadID)
	}

	effectType := "buff"
	if spell.EffectType != templates.EffectBuff {
		effectType = "debuff"
	}
	log.Printf("[SPELL] %s applied %d %s effects to %d squads",
		spell.Name, effectsApplied, effectType, len(result.AffectedSquadIDs))
}
