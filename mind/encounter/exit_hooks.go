package encounter

import (
	"game_main/mind/combatlifecycle"
)

// EncounterExitHooks implements combatlifecycle.ExitHooks for overworld and
// garrison-defense encounters managed by EncounterService. It holds the mode
// coordinator used for player-position restoration so the orchestration in
// combatlifecycle.ExecuteCombatExit can fire it without reaching back into
// encounter state.
type EncounterExitHooks struct {
	modeCoordinator ModeCoordinator
}

// NewEncounterExitHooks builds the hook set used by EncounterService.ExitCombat.
func NewEncounterExitHooks(mc ModeCoordinator) *EncounterExitHooks {
	return &EncounterExitHooks{modeCoordinator: mc}
}

// OnRestorePlayer puts the player camera back where it was before the encounter
// teleport. No-op when the mode coordinator is unset (test setups).
func (h *EncounterExitHooks) OnRestorePlayer(ctx combatlifecycle.ResolutionContext) {
	if h.modeCoordinator == nil {
		return
	}
	if pos := h.modeCoordinator.GetPlayerPosition(); pos != nil {
		*pos = ctx.OriginalPlayerPosition
	}
}
