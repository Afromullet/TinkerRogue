package simulator

import (
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"game_main/core/common"
	"game_main/core/config"
	"game_main/core/coords"
	"game_main/mind/combatlifecycle"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// TestMain points config.AssetPath at the real resources/assets directory and
// loads game data once, as the simulator's Run does.
func TestMain(m *testing.M) {
	_, thisFile, _, _ := runtime.Caller(0)
	// thisFile = .../tools/combat_analysis/combat_simulator/simulator_test.go
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(thisFile))))
	config.SetAssetRoot(filepath.Join(repoRoot, "resources", "assets"))
	bootstrapECS()
	os.Exit(m.Run())
}

func seedSimulation(seed uint64) {
	common.SetRNGSeed(seed, seed)
	combatlifecycle.SetXPRNG(rand.New(rand.NewSource(int64(seed))))
}

func duelScenario(t *testing.T, nameA, nameB string) Scenario {
	t.Helper()
	pool := NewUnitPool()
	want := "Duel: " + nameA + " vs " + nameB
	for _, s := range GenerateDuelSuite(pool) {
		if s.Name == want {
			return s
		}
	}
	t.Fatalf("scenario %q not found", want)
	return Scenario{}
}

// A melee duel run through RunBattle must be fought by the game's AI through the
// game's turn sequence and reach a decision. This is the regression check for the
// turn sequence (design plan, Tier 1 item 5): if CombatService.EndTurn stops
// running AI turns, stops detecting victory, or the AI stops acting headlessly,
// this fails.
func TestRunBattle_MeleeDuelIsDecidedByTheRealAI(t *testing.T) {
	seedSimulation(1)
	scenario := duelScenario(t, "Knight", "Fighter")

	manager := newSimManager()
	sideA, sideB := createScenarioSquads(manager, scenario)
	record := RunBattle(manager, sideA, sideB)
	if record == nil {
		t.Fatal("RunBattle returned nil")
	}

	if record.VictorName != "Side A" && record.VictorName != "Side B" {
		t.Errorf("victor = %q, want one of the two sides", record.VictorName)
	}
	if record.FinalRound < 2 || record.FinalRound > maxRounds {
		t.Errorf("final round = %d, want a multi-round battle decided within %d rounds", record.FinalRound, maxRounds)
	}
	if len(record.Engagements) == 0 {
		t.Fatal("no engagements recorded")
	}

	// Both sides attacked, and engagements carry the round they happened in.
	attackers := map[ecs.EntityID]bool{}
	lastRound := 0
	for _, e := range record.Engagements {
		attackers[e.CombatLog.AttackerSquadID] = true
		if e.Round < lastRound {
			t.Errorf("engagement %d is in round %d, after one in round %d", e.Index, e.Round, lastRound)
		}
		lastRound = e.Round
	}
	if !attackers[sideA[0]] || !attackers[sideB[0]] {
		t.Errorf("attackers = %v, want both %d and %d", attackers, sideA[0], sideB[0])
	}
	if lastRound < 2 {
		t.Errorf("all engagements are in round %d; the recorder is not following the turn sequence", lastRound)
	}

	// Exactly one side has a living squad.
	aAlive := !squadcore.IsSquadDestroyed(sideA[0], manager)
	bAlive := !squadcore.IsSquadDestroyed(sideB[0], manager)
	if aAlive == bAlive {
		t.Errorf("side A alive = %v, side B alive = %v; want exactly one survivor", aAlive, bAlive)
	}
	if (record.VictorName == "Side A") != aAlive {
		t.Errorf("victor %q does not match the surviving side (A alive: %v)", record.VictorName, aAlive)
	}
}

// The AI moves squads in simulated battles; the simulator no longer has its own
// stand-still-and-trade-blows loop.
func TestRunBattle_SquadsCanMove(t *testing.T) {
	seedSimulation(1)
	scenario := duelScenario(t, "Knight", "Ranger")

	manager := newSimManager()
	sideA, sideB := createScenarioSquads(manager, scenario)
	start := map[ecs.EntityID]coords.LogicalPosition{}
	for _, id := range append(append([]ecs.EntityID{}, sideA...), sideB...) {
		pos, err := combatstate.GetSquadMapPosition(id, manager)
		if err != nil {
			t.Fatalf("squad %d has no position: %v", id, err)
		}
		start[id] = pos
	}

	if RunBattle(manager, sideA, sideB) == nil {
		t.Fatal("RunBattle returned nil")
	}

	moved := false
	for id, was := range start {
		if pos, err := combatstate.GetSquadMapPosition(id, manager); err == nil && pos != was {
			moved = true
		}
	}
	if !moved {
		t.Error("no surviving squad ended away from its start position; the AI did not move anything")
	}
}
