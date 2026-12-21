package combatservices

import (
	"fmt"

	"game_main/tactical/combat/combatstate"

	"github.com/bytearena/ecs"
)

// AIFactionTurn is what one AI faction did on its turn.
type AIFactionTurn struct {
	FactionID ecs.EntityID
	Attacks   []ExecutedAttack // in execution order; results are already applied
}

// TurnReport is the result of one EndTurn call: everything the simulation did
// before control returned to a player (or the battle ended). Presentation layers
// read it to decide what to animate; nothing in it still needs to be applied.
type TurnReport struct {
	// AITurns lists each AI faction that acted, in order.
	AITurns []AIFactionTurn

	// Victory is non-nil when the battle is over. The caller is responsible for
	// the combat exit (resolution, teardown); the driver only detects the outcome.
	Victory *VictoryCheckResult

	// CurrentFaction and Round describe the turn state when EndTurn returned.
	CurrentFaction ecs.EntityID
	Round          int
}

// Attacks returns every AI attack in the report, in execution order.
func (r *TurnReport) Attacks() []ExecutedAttack {
	var attacks []ExecutedAttack
	for _, turn := range r.AITurns {
		attacks = append(attacks, turn.Attacks...)
	}
	return attacks
}

// EndTurn is the headless turn sequence. It ends the current faction's turn and
// checks for victory; then, while the faction now up is AI-controlled, it lets
// that faction act, ends its turn and checks for victory again. It returns when a
// player-controlled faction is up, the battle is over, or every faction has had
// one AI turn (so a battle with no player faction returns once per round).
//
// Returns an error only if the turn could not be ended (no active combat).
func (cs *CombatService) EndTurn() (*TurnReport, error) {
	report := &TurnReport{}

	// One pass over the turn order at most, so all-AI battles cannot loop forever.
	maxAITurns := len(combatstate.GetAllFactions(cs.EntityManager))

	for {
		if err := cs.TurnManager.EndTurn(); err != nil {
			return nil, fmt.Errorf("end turn: %w", err)
		}
		cs.syncRecorderRound()

		if result := cs.CheckVictoryCondition(); result.BattleOver {
			report.Victory = result
			break
		}

		if len(report.AITurns) >= maxAITurns {
			break
		}
		turn, isAI := cs.PlayAITurn()
		if !isAI {
			break
		}
		report.AITurns = append(report.AITurns, turn)
	}

	report.CurrentFaction = cs.TurnManager.GetCurrentFaction()
	report.Round = cs.TurnManager.GetCurrentRound()
	return report, nil
}

// PlayAITurn lets the current faction act if it is AI-controlled. It does not end
// the turn. Returns false (and does nothing) when the current faction is
// player-controlled or there is no active combat. EndTurn calls this for every AI
// faction it reaches; call it directly only to play an AI faction that is first in
// the turn order, before any EndTurn.
func (cs *CombatService) PlayAITurn() (AIFactionTurn, bool) {
	factionID := cs.TurnManager.GetCurrentFaction()
	if factionID == 0 {
		return AIFactionTurn{}, false
	}
	factionData := combatstate.GetFactionData(factionID, cs.EntityManager)
	if factionData == nil || factionData.IsPlayerControlled {
		return AIFactionTurn{}, false
	}

	turn := AIFactionTurn{FactionID: factionID}
	if controller := cs.AI.Controller(); controller != nil {
		turn.Attacks = controller.DecideFactionTurn(factionID)
	}
	return turn, true
}

// syncRecorderRound keeps the battle recorder on the turn manager's round.
func (cs *CombatService) syncRecorderRound() {
	if cs.BattleRecorder != nil && cs.BattleRecorder.IsEnabled() {
		cs.BattleRecorder.SetCurrentRound(cs.TurnManager.GetCurrentRound())
	}
}
