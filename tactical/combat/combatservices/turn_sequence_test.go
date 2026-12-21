package combatservices

// Tests for the headless combat turn sequence, CombatService.EndTurn. They were
// written as characterization tests against the sequence while it still lived in
// gui/guicombat/combat_turn_flow.go (design plan, Tier 1 item 5) and now pin the
// driver that replaced it: who acts, when state is reset, when victory is detected.

import (
	"testing"

	"game_main/core/common"
	"game_main/core/coords"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/powers/effects"
	"game_main/tactical/powers/perks"
	"game_main/tactical/squads/squadcore"
	testfx "game_main/testing"

	"github.com/bytearena/ecs"
)

const testUnitSpeed = 5

// scriptedAI records which factions it was asked to play, runs an optional script
// for each call, and reports a fixed list of attacks.
type scriptedAI struct {
	decided []ecs.EntityID
	onTurn  func(factionID ecs.EntityID)
	attacks []ExecutedAttack
}

func (a *scriptedAI) DecideFactionTurn(factionID ecs.EntityID) []ExecutedAttack {
	a.decided = append(a.decided, factionID)
	if a.onTurn != nil {
		a.onTurn(factionID)
	}
	return a.attacks
}
func (a *scriptedAI) Reset() {}

type turnFixture struct {
	manager       *common.EntityManager
	cs            *CombatService
	ai            *scriptedAI
	playerFaction ecs.EntityID
	enemyFaction  ecs.EntityID
	playerSquad   ecs.EntityID
	enemySquad    ecs.EntityID
	turnEndRounds []int // rounds reported to the GUI turn-end hook, in order
}

func newTestSquad(manager *common.EntityManager, name string, units int) ecs.EntityID {
	squadEntity := manager.World.NewEntity()
	squadID := squadEntity.GetID()
	squadEntity.AddComponent(squadcore.SquadComponent, &squadcore.SquadData{SquadID: squadID, Name: name})

	for i := 0; i < units; i++ {
		unit := manager.World.NewEntity()
		unit.AddComponent(common.AttributeComponent, &common.Attributes{
			Strength: 10, Dexterity: 10, Armor: 2, Weapon: 2,
			MovementSpeed: testUnitSpeed, AttackRange: 1,
			CurrentHealth: 30, CanAct: true,
		})
		unit.AddComponent(squadcore.SquadMemberComponent, &squadcore.SquadMemberData{SquadID: squadID})
		unit.AddComponent(squadcore.GridPositionComponent, &squadcore.GridPositionData{
			AnchorRow: i / 3, AnchorCol: i % 3, CellWidth: 1, CellHeight: 1,
		})
	}
	return squadID
}

// newTurnFixture builds one player faction and one AI faction with one squad each
// and starts combat.
func newTurnFixture(t *testing.T) *turnFixture {
	t.Helper()
	manager := testfx.NewTestEntityManager()
	cs := NewCombatService(manager)

	f := &turnFixture{manager: manager, cs: cs, ai: &scriptedAI{}}
	cs.AI.Install(f.ai, &fakeThreatProvider{}, func(ecs.EntityID) ThreatLayerEvaluator { return fakeEvaluator{} })
	cs.SetOnTurnEndGUI(func(round int) { f.turnEndRounds = append(f.turnEndRounds, round) })

	f.playerFaction = combatstate.CreateCombatFaction(manager, "Player", true)
	f.enemyFaction = combatstate.CreateCombatFaction(manager, "Enemy", false)
	f.playerSquad = newTestSquad(manager, "Player Squad", 3)
	f.enemySquad = newTestSquad(manager, "Enemy Squad", 3)

	if err := combatstate.AddSquadToFaction(manager, f.playerFaction, f.playerSquad, coords.LogicalPosition{X: 5, Y: 5}); err != nil {
		t.Fatalf("add player squad: %v", err)
	}
	if err := combatstate.AddSquadToFaction(manager, f.enemyFaction, f.enemySquad, coords.LogicalPosition{X: 15, Y: 15}); err != nil {
		t.Fatalf("add enemy squad: %v", err)
	}
	if err := cs.InitializeCombat([]ecs.EntityID{f.playerFaction, f.enemyFaction}); err != nil {
		t.Fatalf("InitializeCombat: %v", err)
	}
	return f
}

func (f *turnFixture) isPlayerTurn() bool {
	return f.cs.TurnManager.GetCurrentFaction() == f.playerFaction
}

func (f *turnFixture) actionState(squadID ecs.EntityID) *combatstate.ActionStateData {
	return combatstate.GetActionState(squadID, f.manager)
}

func (f *turnFixture) killSquad(squadID ecs.EntityID) {
	for _, unitID := range squadcore.GetUnitIDsInSquad(squadID, f.manager) {
		common.GetComponentTypeByID[*common.Attributes](f.manager, unitID, common.AttributeComponent).CurrentHealth = 0
	}
}

// endTurn calls the driver and returns the victory result, nil while the battle continues.
func (f *turnFixture) endTurn(t *testing.T) *VictoryCheckResult {
	t.Helper()
	report, err := f.cs.EndTurn()
	if err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	return report.Victory
}

// advanceToPlayerTurn makes the player the current faction (turn order is shuffled).
func (f *turnFixture) advanceToPlayerTurn(t *testing.T) {
	t.Helper()
	if !f.isPlayerTurn() {
		if err := f.cs.TurnManager.EndTurn(); err != nil {
			t.Fatalf("EndTurn: %v", err)
		}
	}
	if !f.isPlayerTurn() {
		t.Fatal("could not reach the player's turn")
	}
	f.ai.decided = nil
	f.turnEndRounds = nil
}

func TestTurnSequence_InitialState(t *testing.T) {
	f := newTurnFixture(t)
	tm := f.cs.TurnManager

	if got := tm.GetCurrentRound(); got != 1 {
		t.Errorf("round = %d, want 1", got)
	}
	if cur := tm.GetCurrentFaction(); cur != f.playerFaction && cur != f.enemyFaction {
		t.Errorf("current faction %d is neither faction", cur)
	}
	for _, squadID := range []ecs.EntityID{f.playerSquad, f.enemySquad} {
		as := f.actionState(squadID)
		if as == nil {
			t.Fatalf("squad %d has no action state", squadID)
		}
		if as.HasActed || combatstate.HasMoved(as) || combatstate.MovementRemaining(as) != testUnitSpeed {
			t.Errorf("squad %d initial action state = %+v", squadID, *as)
		}
	}
	if len(f.ai.decided) != 0 {
		t.Errorf("AI was asked to act during initialization: %v", f.ai.decided)
	}
	if len(f.turnEndRounds) != 0 {
		t.Errorf("turn-end hook fired during initialization: %v", f.turnEndRounds)
	}
	if result := f.cs.CheckVictoryCondition(); result.BattleOver {
		t.Error("battle reported over at start")
	}
}

func TestTurnSequence_EndTurnAlternatesAndCountsRounds(t *testing.T) {
	f := newTurnFixture(t)
	tm := f.cs.TurnManager
	first := tm.GetCurrentFaction()

	if err := tm.EndTurn(); err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	second := tm.GetCurrentFaction()
	if second == first {
		t.Error("EndTurn did not change the current faction")
	}
	if got := tm.GetCurrentRound(); got != 1 {
		t.Errorf("round after first EndTurn = %d, want 1", got)
	}

	if err := tm.EndTurn(); err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	if tm.GetCurrentFaction() != first {
		t.Error("turn order did not wrap to the first faction")
	}
	if got := tm.GetCurrentRound(); got != 2 {
		t.Errorf("round after wrap = %d, want 2", got)
	}

	// The turn-end hook fires once per EndTurn, after the round counter has advanced.
	if len(f.turnEndRounds) != 2 || f.turnEndRounds[0] != 1 || f.turnEndRounds[1] != 2 {
		t.Errorf("turn-end hook rounds = %v, want [1 2]", f.turnEndRounds)
	}
}

func TestTurnSequence_ActionStateResetsOnlyAtOwnTurnStart(t *testing.T) {
	f := newTurnFixture(t)
	f.advanceToPlayerTurn(t)

	combatstate.MarkSquadAsActed(f.playerSquad, f.manager)
	combatstate.SpendMovement(f.playerSquad, 3, f.manager)

	// Enemy turn starts: the player's spent state is untouched.
	if err := f.cs.TurnManager.EndTurn(); err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	as := f.actionState(f.playerSquad)
	if !as.HasActed || !combatstate.HasMoved(as) || combatstate.MovementRemaining(as) != testUnitSpeed-3 {
		t.Errorf("player state changed at enemy turn start: %+v", *as)
	}

	// Player turn starts again: reset.
	if err := f.cs.TurnManager.EndTurn(); err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	as = f.actionState(f.playerSquad)
	if as.HasActed || combatstate.HasMoved(as) || combatstate.MovementRemaining(as) != testUnitSpeed {
		t.Errorf("player state not reset at own turn start: %+v", *as)
	}
}

func TestTurnSequence_MovementAllowanceFollowsCurrentSpeed(t *testing.T) {
	f := newTurnFixture(t)
	f.advanceToPlayerTurn(t)

	unitID := squadcore.GetUnitIDsInSquad(f.playerSquad, f.manager)[0]
	effects.ApplyEffect(unitID, effects.ActiveEffect{
		Name: "Slow", Stat: effects.StatMovementSpeed, Modifier: -2, RemainingTurns: 3,
	}, f.manager)

	f.endTurn(t) // enemy plays, back to the player
	if got := combatstate.MovementRemaining(f.actionState(f.playerSquad)); got != testUnitSpeed-2 {
		t.Errorf("movement allowance with a slowed unit = %d, want %d", got, testUnitSpeed-2)
	}
}

func TestTurnSequence_EffectsTickAtOwnTurnStart(t *testing.T) {
	f := newTurnFixture(t)
	f.advanceToPlayerTurn(t)

	unitID := squadcore.GetUnitIDsInSquad(f.playerSquad, f.manager)[0]
	attr := common.GetComponentTypeByID[*common.Attributes](f.manager, unitID, common.AttributeComponent)
	base := attr.Strength
	effects.ApplyEffect(unitID, effects.ActiveEffect{
		Name: "Might", Stat: effects.StatStrength, Modifier: 4, RemainingTurns: 2,
	}, f.manager)

	// Enemy turn start does not tick the player's effect.
	if err := f.cs.TurnManager.EndTurn(); err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	if attr.Strength != base+4 {
		t.Errorf("effect changed at enemy turn start: strength %d", attr.Strength)
	}

	// Player's next turn start: one tick, still active.
	if err := f.cs.TurnManager.EndTurn(); err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	if attr.Strength != base+4 {
		t.Errorf("2-turn effect gone after one own-turn start: strength %d", attr.Strength)
	}

	// Player's turn start after that: expired and reversed.
	f.endTurn(t)
	if attr.Strength != base {
		t.Errorf("2-turn effect still applied after two own-turn starts: strength %d, want %d", attr.Strength, base)
	}
	if effects.HasActiveEffects(unitID, f.manager) {
		t.Error("expired effect still listed")
	}
}

func TestTurnSequence_EndTurnRunsEachAIFactionOnce(t *testing.T) {
	f := newTurnFixture(t)
	f.advanceToPlayerTurn(t)
	round := f.cs.TurnManager.GetCurrentRound()

	if result := f.endTurn(t); result != nil {
		t.Fatalf("battle ended unexpectedly: %+v", result)
	}

	if len(f.ai.decided) != 1 || f.ai.decided[0] != f.enemyFaction {
		t.Errorf("AI decisions = %v, want exactly [%d]", f.ai.decided, f.enemyFaction)
	}
	if !f.isPlayerTurn() {
		t.Error("control did not return to the player")
	}
	if len(f.turnEndRounds) != 2 {
		t.Errorf("turn-end hook fired %d times, want 2 (player end, AI end)", len(f.turnEndRounds))
	}
	if got := f.cs.TurnManager.GetCurrentRound(); got != round && got != round+1 {
		t.Errorf("round went from %d to %d in one player End Turn", round, got)
	}
}

func TestTurnSequence_VictoryIsDetectedAfterEndTurnNotBefore(t *testing.T) {
	f := newTurnFixture(t)
	f.advanceToPlayerTurn(t)

	// The enemy squad dies during the player's turn. Nothing ends the battle until
	// the turn is ended: the victory check runs only inside EndTurn.
	f.killSquad(f.enemySquad)
	if cur := f.cs.TurnManager.GetCurrentFaction(); cur != f.playerFaction {
		t.Errorf("current faction changed by a squad dying: %d", cur)
	}

	result := f.endTurn(t)
	if result == nil {
		t.Fatal("battle not reported over after End Turn")
	}
	if !result.IsPlayerVictory || result.VictorFaction != f.playerFaction {
		t.Errorf("victory result = %+v, want player victory", *result)
	}
	if len(result.DefeatedFactions) != 1 || result.DefeatedFactions[0] != f.enemyFaction {
		t.Errorf("defeated factions = %v, want [%d]", result.DefeatedFactions, f.enemyFaction)
	}
	// The battle ended before the defeated AI faction was asked to act.
	if len(f.ai.decided) != 0 {
		t.Errorf("defeated AI faction was asked to act: %v", f.ai.decided)
	}
}

func TestTurnSequence_DefeatDuringAITurn(t *testing.T) {
	f := newTurnFixture(t)
	f.advanceToPlayerTurn(t)
	f.ai.onTurn = func(ecs.EntityID) { f.killSquad(f.playerSquad) }

	result := f.endTurn(t)
	if result == nil {
		t.Fatal("battle not reported over after the AI wiped the player")
	}
	if result.IsPlayerVictory || result.VictorFaction != f.enemyFaction {
		t.Errorf("victory result = %+v, want enemy victory", *result)
	}
	if len(f.ai.decided) != 1 {
		t.Errorf("AI decisions = %v, want one", f.ai.decided)
	}
}

func TestTurnSequence_MutualDestructionHasNoVictor(t *testing.T) {
	f := newTurnFixture(t)
	f.killSquad(f.playerSquad)
	f.killSquad(f.enemySquad)

	result := f.cs.CheckVictoryCondition()
	if !result.BattleOver {
		t.Fatal("battle not over with every squad destroyed")
	}
	if result.IsPlayerVictory || result.VictorFaction != 0 || result.VictorName != "Unknown" {
		t.Errorf("result = %+v, want no victor", *result)
	}
}

func TestTurnSequence_TeardownEndsTheTurnCycle(t *testing.T) {
	f := newTurnFixture(t)
	f.cs.TeardownCombat([]ecs.EntityID{f.enemySquad})

	if got := f.cs.TurnManager.GetCurrentFaction(); got != 0 {
		t.Errorf("current faction after teardown = %d, want 0", got)
	}
	if got := f.cs.TurnManager.GetCurrentRound(); got != 0 {
		t.Errorf("round after teardown = %d, want 0", got)
	}
	if err := f.cs.TurnManager.EndTurn(); err == nil {
		t.Error("EndTurn succeeded after teardown")
	}
	if f.manager.FindEntityByID(f.enemySquad) != nil {
		t.Error("enemy squad survived teardown")
	}
	if f.manager.FindEntityByID(f.playerSquad) == nil {
		t.Error("player squad was disposed by teardown")
	}
	if combatstate.GetSquadFaction(f.playerSquad, f.manager) != 0 {
		t.Error("player squad still has faction membership after teardown")
	}
}

func TestTurnSequence_ReportDescribesWhatHappened(t *testing.T) {
	f := newTurnFixture(t)
	f.advanceToPlayerTurn(t)
	f.ai.attacks = []ExecutedAttack{{AttackerID: f.enemySquad, DefenderID: f.playerSquad}}

	report, err := f.cs.EndTurn()
	if err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	if report.Victory != nil {
		t.Fatalf("unexpected victory: %+v", *report.Victory)
	}
	if len(report.AITurns) != 1 || report.AITurns[0].FactionID != f.enemyFaction {
		t.Fatalf("AI turns = %+v, want one turn by faction %d", report.AITurns, f.enemyFaction)
	}
	attacks := report.Attacks()
	if len(attacks) != 1 || attacks[0].AttackerID != f.enemySquad || attacks[0].DefenderID != f.playerSquad {
		t.Errorf("attacks = %+v", attacks)
	}
	if report.CurrentFaction != f.playerFaction {
		t.Errorf("current faction = %d, want player %d", report.CurrentFaction, f.playerFaction)
	}
	if report.Round != f.cs.TurnManager.GetCurrentRound() {
		t.Errorf("report round %d != turn manager round %d", report.Round, f.cs.TurnManager.GetCurrentRound())
	}
}

// With no player faction the driver must still return: one AI turn per faction per call.
func TestTurnSequence_AllAIBattleReturnsEachRound(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	cs := NewCombatService(manager)
	ai := &scriptedAI{}
	cs.AI.Install(ai, &fakeThreatProvider{}, func(ecs.EntityID) ThreatLayerEvaluator { return fakeEvaluator{} })

	a := combatstate.CreateCombatFaction(manager, "A", false)
	b := combatstate.CreateCombatFaction(manager, "B", false)
	squadA := newTestSquad(manager, "A", 1)
	squadB := newTestSquad(manager, "B", 1)
	if err := combatstate.AddSquadToFaction(manager, a, squadA, coords.LogicalPosition{X: 1, Y: 1}); err != nil {
		t.Fatal(err)
	}
	if err := combatstate.AddSquadToFaction(manager, b, squadB, coords.LogicalPosition{X: 9, Y: 9}); err != nil {
		t.Fatal(err)
	}
	if err := cs.InitializeCombat([]ecs.EntityID{a, b}); err != nil {
		t.Fatal(err)
	}

	// The faction that is first in the order plays through PlayAITurn.
	first, isAI := cs.PlayAITurn()
	if !isAI || first.FactionID != cs.TurnManager.GetCurrentFaction() {
		t.Fatalf("PlayAITurn = %+v, %v", first, isAI)
	}

	report, err := cs.EndTurn()
	if err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	if report.Victory != nil {
		t.Fatalf("unexpected victory: %+v", *report.Victory)
	}
	if len(report.AITurns) != 2 {
		t.Errorf("AI turns in one call = %d, want 2 (one per faction)", len(report.AITurns))
	}
	if len(ai.decided) != 3 {
		t.Errorf("total AI decisions = %d, want 3", len(ai.decided))
	}
}

func TestTurnSequence_PlayAITurnIgnoresPlayerFaction(t *testing.T) {
	f := newTurnFixture(t)
	f.advanceToPlayerTurn(t)

	if _, isAI := f.cs.PlayAITurn(); isAI {
		t.Error("PlayAITurn acted for a player-controlled faction")
	}
	if len(f.ai.decided) != 0 {
		t.Errorf("AI was asked to act on the player's turn: %v", f.ai.decided)
	}
}

func TestTurnSequence_EndTurnWithoutCombatIsAnError(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	cs := NewCombatService(manager)
	if _, err := cs.EndTurn(); err == nil {
		t.Error("EndTurn succeeded with no active combat")
	}
}

// Bug C23: perks that prepare at turn start must be ready for every faction when
// combat begins, not only for the faction that acts first. Resolute's HP snapshot
// is the case that mattered: without it the perk could not save a unit during the
// opening enemy turn.
func TestInitializeCombat_PreparesPerksForEveryFaction(t *testing.T) {
	manager := testfx.NewTestEntityManager()
	cs := NewCombatService(manager)

	player := combatstate.CreateCombatFaction(manager, "Player", true)
	enemy := combatstate.CreateCombatFaction(manager, "Enemy", false)
	playerSquad := newTestSquad(manager, "Player Squad", 2)
	enemySquad := newTestSquad(manager, "Enemy Squad", 2)
	for _, squadID := range []ecs.EntityID{playerSquad, enemySquad} {
		manager.FindEntityByID(squadID).AddComponent(perks.PerkSlotComponent,
			&perks.PerkSlotData{PerkIDs: []perks.PerkID{perks.PerkResolute}})
	}
	if err := combatstate.AddSquadToFaction(manager, player, playerSquad, coords.LogicalPosition{X: 5, Y: 5}); err != nil {
		t.Fatal(err)
	}
	if err := combatstate.AddSquadToFaction(manager, enemy, enemySquad, coords.LogicalPosition{X: 15, Y: 15}); err != nil {
		t.Fatal(err)
	}
	if err := cs.InitializeCombat([]ecs.EntityID{player, enemy}); err != nil {
		t.Fatalf("InitializeCombat: %v", err)
	}

	for name, squadID := range map[string]ecs.EntityID{"player": playerSquad, "enemy": enemySquad} {
		roundState := perks.GetRoundState(squadID, manager)
		if roundState == nil {
			t.Fatalf("%s squad has no perk state", name)
		}
		state := perks.GetBattleState[*perks.ResoluteState](roundState, perks.PerkResolute)
		if state == nil {
			t.Errorf("%s squad: Resolute was not prepared at combat start", name)
			continue
		}
		for _, unitID := range squadcore.GetUnitIDsInSquad(squadID, manager) {
			if state.RoundStartHP[unitID] != 30 {
				t.Errorf("%s squad: unit %d snapshot HP = %d, want 30", name, unitID, state.RoundStartHP[unitID])
			}
		}
	}

	// Ending turns no longer wipes what the turn start set up (bug C1).
	if _, err := cs.EndTurn(); err != nil {
		t.Fatalf("EndTurn: %v", err)
	}
	for _, squadID := range []ecs.EntityID{playerSquad, enemySquad} {
		if perks.GetBattleState[*perks.ResoluteState](perks.GetRoundState(squadID, manager), perks.PerkResolute) == nil {
			t.Errorf("squad %d lost its Resolute state after End Turn", squadID)
		}
	}
}
