package tick

import (
	"os"
	"testing"

	"game_main/campaign/overworld/core"
	"game_main/campaign/overworld/threat"
	"game_main/campaign/overworld/victory"
	"game_main/core/common"
	"game_main/core/coords"
	"game_main/templates"
	testfx "game_main/testing"
)

func TestMain(m *testing.M) {
	testfx.UseRealAssets()
	if err := templates.ReadGameData(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func newThreatAt(t *testing.T, manager *common.EntityManager, x, intensity int) {
	t.Helper()
	// No faction exists to act in these tests, and a threat needs many ticks to
	// grow, so the nodes created here are the whole world.
	if id := threat.CreateThreatNode(manager, coords.LogicalPosition{X: x, Y: 3}, "necromancer", intensity, 0); id == 0 {
		t.Fatal("CreateThreatNode failed")
	}
}

// A map on which no threat has appeared yet is not a victory.
func TestAdvanceTick_NoThreatsYetIsNotVictory(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	CreateTickStateEntity(manager)

	result, err := AdvanceTick(manager)
	if err != nil {
		t.Fatal(err)
	}
	if result.GameOver != core.VictoryNone || core.GetTickState(manager).IsGameOver {
		t.Fatalf("game over on an empty map: %+v", result)
	}
}

// Eliminating every threat wins, the tick stops, and the result is reported once.
func TestAdvanceTick_EliminatingAllThreatsWins(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	CreateTickStateEntity(manager)
	newThreatAt(t, manager, 3, 1)

	if result, _ := AdvanceTick(manager); result.GameOver != core.VictoryNone {
		t.Fatalf("game over while a threat stands: %+v", result)
	}

	for _, r := range core.OverworldNodeView.Get() {
		threat.DestroyThreatNode(manager, r.Entity)
	}

	result, err := AdvanceTick(manager)
	if err != nil {
		t.Fatal(err)
	}
	if result.GameOver != core.VictoryPlayerWins || result.GameOverReason == "" {
		t.Fatalf("result = %+v, want a win with a reason", result)
	}
	tickState := core.GetTickState(manager)
	if !tickState.IsGameOver {
		t.Fatal("IsGameOver not set")
	}
	if state := victory.GetVictoryState(manager); state.Condition != core.VictoryPlayerWins {
		t.Errorf("victory state = %+v, want a recorded win", *state)
	}

	// Nothing advances after the end
	tickBefore := tickState.CurrentTick
	after, _ := AdvanceTick(manager)
	if tickState.CurrentTick != tickBefore || after.GameOver != core.VictoryNone {
		t.Errorf("tick advanced after game over: tick %d -> %d, result %+v", tickBefore, tickState.CurrentTick, after)
	}
}

// Too many powerful threats loses.
func TestAdvanceTick_TooManyPowerfulThreatsLoses(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	CreateTickStateEntity(manager)

	conditions := templates.OverworldConfigTemplate.VictoryConditions
	for i := 0; i < conditions.MaxHighIntensityThreats; i++ {
		newThreatAt(t, manager, 3+i*2, conditions.HighIntensityThreshold)
	}

	result, err := AdvanceTick(manager)
	if err != nil {
		t.Fatal(err)
	}
	if result.GameOver != core.VictoryPlayerLoses {
		t.Fatalf("result = %+v, want a defeat", result)
	}
	if !core.GetTickState(manager).IsGameOver {
		t.Error("IsGameOver not set on defeat")
	}
}
