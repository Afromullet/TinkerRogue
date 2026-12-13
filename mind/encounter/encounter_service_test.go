package encounter

import (
	"testing"

	"game_main/core/coords"
	"game_main/mind/combatlifecycle"
	rstr "game_main/tactical/squads/roster"
	testfx "game_main/testing"

	"github.com/bytearena/ecs"
)

// fakeModeCoordinator stands in for the GUI coordinator. ResetTacticalState is
// counted because the GUI also resets tactical state on every End Turn; nothing
// the encounter needs may live there.
type fakeModeCoordinator struct {
	pos    coords.LogicalPosition
	resets int
}

func (f *fakeModeCoordinator) ResetTacticalState()                        { f.resets++ }
func (f *fakeModeCoordinator) EnterCombatMode() error                     { return nil }
func (f *fakeModeCoordinator) GetPlayerEntityID() ecs.EntityID            { return 0 }
func (f *fakeModeCoordinator) GetPlayerPosition() *coords.LogicalPosition { return &f.pos }

// The post-combat destination is derived from the active encounter for as long as
// the encounter is active (bug L5: it used to live in GUI state that End Turn cleared).
func TestPostCombatReturnMode_DerivedFromActiveEncounter(t *testing.T) {
	cases := []struct {
		name       string
		combatType combatlifecycle.CombatType
		want       string
	}{
		{"raid", combatlifecycle.CombatTypeRaid, combatlifecycle.PostCombatReturnRaid},
		{"overworld", combatlifecycle.CombatTypeOverworld, ""},
		{"garrison defense", combatlifecycle.CombatTypeGarrisonDefense, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager := testfx.NewTestEntityManager()
			mc := &fakeModeCoordinator{pos: coords.LogicalPosition{X: 3, Y: 4}}
			es := NewEncounterService(manager, mc)

			if got := es.PostCombatReturnMode(); got != "" {
				t.Fatalf("no active encounter: got %q, want empty", got)
			}

			setup := &combatlifecycle.CombatSetup{
				Type:           tc.combatType,
				CombatPosition: coords.LogicalPosition{X: 20, Y: 20},
			}
			if err := es.TransitionToCombat(setup); err != nil {
				t.Fatalf("TransitionToCombat: %v", err)
			}

			// Several End Turns later the answer must be unchanged.
			for i := 0; i < 3; i++ {
				mc.ResetTacticalState()
				if got := es.PostCombatReturnMode(); got != tc.want {
					t.Fatalf("after %d resets: got %q, want %q", i+1, got, tc.want)
				}
			}

			var callbackFired bool
			es.SetPostCombatCallback(func(combatlifecycle.CombatExitReason, *combatlifecycle.EncounterOutcome, *combatlifecycle.ResolutionResult) {
				callbackFired = true
			})
			es.ExitCombat(combatlifecycle.ExitVictory, &combatlifecycle.EncounterOutcome{IsPlayerVictory: true}, nil)

			if !callbackFired {
				t.Error("post-combat callback did not fire")
			}
			if got := es.GetCurrentEncounterID(); got != 0 {
				t.Errorf("encounter still active after ExitCombat: %d", got)
			}
			if got := es.PostCombatReturnMode(); got != "" {
				t.Errorf("after ExitCombat: got %q, want empty", got)
			}
			if mc.pos != (coords.LogicalPosition{X: 3, Y: 4}) {
				t.Errorf("player position not restored: %+v", mc.pos)
			}

			// A second battle can start: the previous one did not leave the encounter active.
			if err := es.TransitionToCombat(setup); err != nil {
				t.Errorf("second TransitionToCombat: %v", err)
			}
		})
	}
}

// Combat disposes dead units and destroyed squads; the exit path drops them from
// the rosters (bug R1).
func TestExitCombat_PrunesRosters(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	es := NewEncounterService(manager, &fakeModeCoordinator{})

	owner := manager.World.NewEntity()
	units := rstr.NewUnitRoster(5)
	squads := rstr.NewSquadRoster(5)
	owner.AddComponent(rstr.UnitRosterComponent, units)
	owner.AddComponent(rstr.SquadRosterComponent, squads)

	survivor := manager.World.NewEntity()
	casualty := manager.World.NewEntity()
	lostSquad := manager.World.NewEntity()
	for _, id := range []ecs.EntityID{survivor.GetID(), casualty.GetID()} {
		if err := units.AddUnit(id); err != nil {
			t.Fatal(err)
		}
	}
	if err := squads.AddSquad(lostSquad.GetID()); err != nil {
		t.Fatal(err)
	}

	if err := es.TransitionToCombat(&combatlifecycle.CombatSetup{}); err != nil {
		t.Fatalf("TransitionToCombat: %v", err)
	}
	manager.World.DisposeEntities(casualty, lostSquad) // what combat does to the dead
	es.ExitCombat(combatlifecycle.ExitVictory, &combatlifecycle.EncounterOutcome{IsPlayerVictory: true}, nil)

	if len(units.UnitIDs) != 1 || units.UnitIDs[0] != survivor.GetID() {
		t.Errorf("unit roster after combat = %v, want only the survivor", units.UnitIDs)
	}
	if len(squads.OwnedSquads) != 0 {
		t.Errorf("squad roster after combat = %v, want empty", squads.OwnedSquads)
	}
}
