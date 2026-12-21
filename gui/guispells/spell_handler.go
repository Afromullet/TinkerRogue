package guispells

import (
	"game_main/core/coords"
	"game_main/gui/framework"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/powers/spells"
	"game_main/templates"
	"game_main/visual/graphics"
	"game_main/visual/vfx"
)

// SpellCastingHandler manages the full spell casting workflow:
// spell list display, targeting mode, and execution.
type SpellCastingHandler struct {
	deps *SpellCastingDeps

	// AoE targeting state. The area itself is computed by spells.AreaTiles; the
	// handler only remembers which spell is being aimed, its facing, and which
	// tiles it last tinted.
	aoeSpell     *templates.SpellDefinition
	aoeDirection spells.ShapeDirection
	prevIndices  []int // for clearing highlights
}

// NewSpellCastingHandler creates a new spell casting handler.
func NewSpellCastingHandler(deps *SpellCastingDeps) *SpellCastingHandler {
	return &SpellCastingHandler{
		deps: deps,
	}
}

// EnterSpellMode makes spell casting the combat input mode. The handler is the
// single authority for entering and leaving it (enter, cancel, post-cast clear).
func (h *SpellCastingHandler) EnterSpellMode() {
	h.deps.BattleState.EnterInputMode(framework.CombatInputSpell)
}

// SelectSpell validates mana and enters targeting based on spell type.
func (h *SpellCastingHandler) SelectSpell(spellID templates.SpellID) {
	squadID := h.deps.BattleState.SelectedSquadID
	if squadID == 0 {
		return
	}

	if !spells.HasEnoughMana(squadID, spellID, h.deps.ECSManager) {
		return
	}

	spell := templates.GetSpellDefinition(spellID)
	if spell == nil {
		return
	}

	h.deps.BattleState.SelectedSpellID = spellID

	if !spell.IsSingleTarget() {
		// Start AoE targeting with the default facing
		h.aoeSpell = spell
		h.aoeDirection = spells.DefaultShapeDirection
	}
}

// IsInSpellMode returns true if spell mode is active (spell list or targeting).
func (h *SpellCastingHandler) IsInSpellMode() bool {
	return h.deps.BattleState.InInputMode(framework.CombatInputSpell)
}

// IsAoETargeting returns true if currently in AoE targeting mode.
func (h *SpellCastingHandler) IsAoETargeting() bool {
	return h.aoeSpell != nil
}

// HasSelectedSpell returns true if a spell has been selected for targeting.
func (h *SpellCastingHandler) HasSelectedSpell() bool {
	return h.deps.BattleState.SelectedSpellID != ""
}

// CancelSpellMode clears all spell state and overlays.
func (h *SpellCastingHandler) CancelSpellMode() {
	h.ClearOverlay()
	h.deps.BattleState.LeaveInputMode(framework.CombatInputSpell)
	h.deps.BattleState.SelectedSpellID = ""
}

// GetAllSpells returns all spells in the selected squad's spellbook.
func (h *SpellCastingHandler) GetAllSpells() []*templates.SpellDefinition {
	squadID := h.deps.BattleState.SelectedSquadID
	if squadID == 0 {
		return nil
	}
	return spells.GetAllSpells(squadID, h.deps.ECSManager)
}

// GetSquadMana returns the selected squad's current and max mana.
func (h *SpellCastingHandler) GetSquadMana() (current, max int) {
	squadID := h.deps.BattleState.SelectedSquadID
	if squadID == 0 {
		return 0, 0
	}
	mana := spells.GetManaData(squadID, h.deps.ECSManager)
	if mana == nil {
		return 0, 0
	}
	return mana.CurrentMana, mana.MaxMana
}

// CanSelectedSquadCast returns true if the selected squad can cast spells
// (has spells, hasn't acted this turn, and has a valid selection).
func (h *SpellCastingHandler) CanSelectedSquadCast() bool {
	squadID := h.deps.BattleState.SelectedSquadID
	if squadID == 0 {
		return false
	}
	// Check the squad has any spell it can cast
	if len(spells.GetSquadSpellIDs(squadID, h.deps.ECSManager)) == 0 {
		return false
	}
	// Check squad hasn't already acted
	actionState := combatstate.GetActionState(squadID, h.deps.ECSManager)
	if actionState != nil && actionState.HasActed {
		return false
	}
	return true
}

// CastBlockReason returns a human-readable reason why the selected squad cannot cast,
// or an empty string if casting is allowed.
func (h *SpellCastingHandler) CastBlockReason() string {
	squadID := h.deps.BattleState.SelectedSquadID
	if squadID == 0 {
		return "No squad selected"
	}
	if len(spells.GetSquadSpellIDs(squadID, h.deps.ECSManager)) == 0 {
		return "Squad has no spells"
	}
	actionState := combatstate.GetActionState(squadID, h.deps.ECSManager)
	if actionState != nil && actionState.HasActed {
		return "Squad has already acted this turn"
	}
	return ""
}

// --- Targeting ---

// HandleSingleTargetClick processes a click during single-target spell casting.
// Whether the clicked squad is a legal target is decided by ExecuteSpellCast.
func (h *SpellCastingHandler) HandleSingleTargetClick(mouseX, mouseY int) {
	if h.deps.PlayerPos == nil {
		return
	}

	clickedPos := coords.MouseToLogicalPosition(mouseX, mouseY, *h.deps.PlayerPos)
	clickedSquadID := combatstate.GetSquadAtPosition(clickedPos, h.deps.ECSManager)
	if clickedSquadID == 0 {
		return
	}

	h.castSelectedSpell(spells.SpellTarget{SquadID: clickedSquadID})
}

// aoeIndices returns the tile indices of the area being aimed, placed at pos.
func (h *SpellCastingHandler) aoeIndices(pos coords.LogicalPosition) []int {
	return tilesToIndices(spells.AreaTiles(h.aoeSpell.Shape, pos, h.aoeDirection))
}

func tilesToIndices(tiles []coords.LogicalPosition) []int {
	indices := make([]int, len(tiles))
	for i, tile := range tiles {
		indices[i] = coords.CoordManager.LogicalToIndex(tile)
	}
	return indices
}

// HandleAoETargetingFrame updates the area overlay to follow the mouse.
func (h *SpellCastingHandler) HandleAoETargetingFrame(mouseX, mouseY int) {
	if h.aoeSpell == nil || h.deps.PlayerPos == nil || h.deps.GameMap == nil {
		return
	}

	// Clear previous overlay
	if len(h.prevIndices) > 0 {
		h.deps.GameMap.ApplyColorMatrix(h.prevIndices, graphics.NewEmptyMatrix())
	}

	logicalPos := coords.MouseToLogicalPosition(mouseX, mouseY, *h.deps.PlayerPos)
	indices := h.aoeIndices(logicalPos)

	spellOverlay := graphics.ColorMatrix{R: 0.8, G: 0.2, B: 0.8, A: 0.4}
	for _, idx := range indices {
		h.deps.GameMap.ApplyColorMatrixToIndex(idx, spellOverlay)
	}

	h.prevIndices = indices
}

// HandleAoEConfirmClick casts the area spell at the clicked tile with the current
// facing. Which squads it affects is decided by ExecuteSpellCast.
func (h *SpellCastingHandler) HandleAoEConfirmClick(mouseX, mouseY int) {
	if h.aoeSpell == nil || h.deps.PlayerPos == nil {
		return
	}

	logicalPos := coords.MouseToLogicalPosition(mouseX, mouseY, *h.deps.PlayerPos)
	h.castSelectedSpell(spells.SpellTarget{Position: logicalPos, Direction: h.aoeDirection})
}

// RotateShapeLeft rotates a directional area (line, cone) counterclockwise.
func (h *SpellCastingHandler) RotateShapeLeft() {
	if h.aoeSpell != nil && spells.IsDirectional(h.aoeSpell.Shape) {
		h.aoeDirection = spells.RotateLeft(h.aoeDirection)
	}
}

// RotateShapeRight rotates a directional area (line, cone) clockwise.
func (h *SpellCastingHandler) RotateShapeRight() {
	if h.aoeSpell != nil && spells.IsDirectional(h.aoeSpell.Shape) {
		h.aoeDirection = spells.RotateRight(h.aoeDirection)
	}
}

// ClearOverlay removes the targeting overlay from the game map.
func (h *SpellCastingHandler) ClearOverlay() {
	if h.deps.GameMap != nil && len(h.prevIndices) > 0 {
		h.deps.GameMap.ApplyColorMatrix(h.prevIndices, graphics.NewEmptyMatrix())
	}
	h.aoeSpell = nil
	h.prevIndices = nil
}

// --- Execution ---

// castSelectedSpell casts the selected spell at target. All rules (whose turn it
// is, whether the squad has acted, mana, which squads are legal targets) are
// enforced by spells.ExecuteSpellCast, which also uses the squad's action; this
// method only shows the result.
func (h *SpellCastingHandler) castSelectedSpell(target spells.SpellTarget) {
	spellID := h.deps.BattleState.SelectedSpellID
	if spellID == "" {
		return
	}

	spell := templates.GetSpellDefinition(spellID)
	if spell == nil {
		return
	}

	squadID := h.deps.BattleState.SelectedSquadID
	if squadID == 0 {
		return
	}

	result := spells.ExecuteSpellCast(squadID, spellID, target, h.deps.ECSManager)
	if !result.Success {
		return
	}

	// Play the effect where the spell actually landed
	triggerSpellVX(spell, result, h.deps)

	// Clear AoE overlay before changing mode flags
	h.ClearOverlay()

	// Clear spell mode
	h.deps.BattleState.LeaveInputMode(framework.CombatInputSpell)
	h.deps.BattleState.SelectedSpellID = ""
}

// triggerSpellVX creates visual effects for a successful cast. An area spell
// plays on the tiles the cast covered (as placed and rotated); a single-target
// spell plays at each affected squad.
func triggerSpellVX(spell *templates.SpellDefinition, result *spells.SpellCastResult, deps *SpellCastingDeps) {
	playerPos := deps.PlayerPos
	if playerPos == nil {
		return
	}

	if spell.IsAoE() {
		vx := vfx.CreateVisualEffectByType(spell.VXType, 0, 0, spell.VXDuration)
		area := vfx.NewVisualEffectArea(playerPos.X, playerPos.Y, tilesToIndices(result.AffectedTiles), vx)
		vfx.AddVXArea(area)
		return
	}

	for _, squadID := range result.AffectedSquadIDs {
		squadInfo := deps.Queries.GetSquadInfo(squadID)
		if squadInfo == nil || squadInfo.Position == nil {
			continue
		}

		pos := *squadInfo.Position
		sx, sy := coords.CoordManager.LogicalToScreen(pos, playerPos)
		vx := vfx.CreateVisualEffectByType(spell.VXType, int(sx), int(sy), spell.VXDuration)
		vfx.AddVX(vx)
	}
}
