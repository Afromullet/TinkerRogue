package guiartifacts

import (
	"fmt"
	"game_main/core/coords"
	"game_main/gui/framework"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/powers/artifacts"

	"github.com/bytearena/ecs"
)

// ArtifactOption represents a single activatable artifact shown in the panel.
type ArtifactOption struct {
	BehaviorKey string
	Name        string
	Description string
	Available   bool // false if charge is spent
}

// ArtifactActivationHandler manages the full artifact activation workflow:
// artifact list display, targeting mode, and execution.
type ArtifactActivationHandler struct {
	deps      *ArtifactActivationDeps
	playerPos *coords.LogicalPosition
}

// NewArtifactActivationHandler creates a new artifact activation handler.
func NewArtifactActivationHandler(deps *ArtifactActivationDeps) *ArtifactActivationHandler {
	return &ArtifactActivationHandler{
		deps: deps,
	}
}

// SetPlayerPosition sets the player position for viewport calculations.
func (h *ArtifactActivationHandler) SetPlayerPosition(pos *coords.LogicalPosition) {
	h.playerPos = pos
}

// SelectArtifact stores the selected artifact and enters targeting mode
// (or activates immediately for no-target artifacts).
func (h *ArtifactActivationHandler) SelectArtifact(behaviorKey string) {
	if !h.deps.CombatService.CanActivateArtifact(h.playerFactionID(), behaviorKey) {
		return
	}

	targetType := artifacts.GetTargetType(behaviorKey)

	if targetType == artifacts.TargetNone {
		// Execute immediately (e.g. Saboteur's Hourglass)
		h.executeArtifact(behaviorKey, 0)
		return
	}

	h.deps.BattleState.SelectedArtifactBehavior = behaviorKey
}

// HandleTargetClick resolves a click to a squad and activates the selected
// artifact on it. Whether that squad is a legal target is decided by the system.
func (h *ArtifactActivationHandler) HandleTargetClick(mouseX, mouseY int) {
	behaviorKey := h.deps.BattleState.SelectedArtifactBehavior
	if behaviorKey == "" || h.playerPos == nil {
		return
	}

	clickedPos := coords.MouseToLogicalPosition(mouseX, mouseY, *h.playerPos)
	clickedSquadID := combatstate.GetSquadAtPosition(clickedPos, h.deps.CombatService.EntityManager)

	if clickedSquadID == 0 {
		return
	}

	h.executeArtifact(behaviorKey, clickedSquadID)
}

// CancelArtifactMode clears all artifact state.
func (h *ArtifactActivationHandler) CancelArtifactMode() {
	h.deps.BattleState.LeaveInputMode(framework.CombatInputArtifact)
	h.deps.BattleState.SelectedArtifactBehavior = ""
}

// GetAvailableArtifacts returns options for all equipped major artifacts in the player's faction.
func (h *ArtifactActivationHandler) GetAvailableArtifacts() []ArtifactOption {
	encounterID := h.deps.Encounter.GetCurrentEncounterID()
	playerFactionID := h.deps.Queries.GetPlayerFactionForEncounter(encounterID)
	if playerFactionID == 0 {
		return nil
	}

	squadIDs := combatstate.GetSquadsForFaction(playerFactionID, h.deps.CombatService.EntityManager)

	seen := make(map[string]bool)
	var options []ArtifactOption

	for _, squadID := range squadIDs {
		defs := artifacts.GetArtifactDefinitions(squadID, h.deps.CombatService.EntityManager)
		for _, def := range defs {
			if def.Tier != "major" || def.Behavior == "" {
				continue
			}
			// Only include player-activated behaviors
			b := artifacts.GetBehavior(def.Behavior)
			if b == nil || !b.IsPlayerActivated() {
				continue
			}
			if seen[def.Behavior] {
				continue
			}
			seen[def.Behavior] = true

			options = append(options, ArtifactOption{
				BehaviorKey: def.Behavior,
				Name:        def.Name,
				Description: def.Description,
				Available:   h.deps.CombatService.CanActivateArtifact(playerFactionID, def.Behavior),
			})
		}
	}

	return options
}

// IsInArtifactMode returns true if artifact mode is active.
func (h *ArtifactActivationHandler) IsInArtifactMode() bool {
	return h.deps.BattleState.InInputMode(framework.CombatInputArtifact)
}

// HasSelectedArtifact returns true if an artifact has been selected for targeting.
func (h *ArtifactActivationHandler) HasSelectedArtifact() bool {
	return h.deps.BattleState.SelectedArtifactBehavior != ""
}

// --- Internal helpers ---

// playerFactionID returns the player's faction in the current battle (0 if none).
func (h *ArtifactActivationHandler) playerFactionID() ecs.EntityID {
	return h.deps.Queries.GetPlayerFactionForEncounter(h.deps.Encounter.GetCurrentEncounterID())
}

// executeArtifact activates an artifact for the player's faction. All rules are
// enforced by CombatService.ActivateArtifact; this only reports a refusal and
// leaves artifact mode.
func (h *ArtifactActivationHandler) executeArtifact(behaviorKey string, targetSquadID ecs.EntityID) {
	if err := h.deps.CombatService.ActivateArtifact(h.playerFactionID(), behaviorKey, targetSquadID); err != nil {
		fmt.Printf("[ARTIFACT] activation failed: %v\n", err)
	}

	// Clear artifact state regardless of success
	h.deps.BattleState.LeaveInputMode(framework.CombatInputArtifact)
	h.deps.BattleState.SelectedArtifactBehavior = ""
}
