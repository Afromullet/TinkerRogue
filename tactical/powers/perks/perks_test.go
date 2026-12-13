package perks

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"

	"game_main/core/common"
	"game_main/core/config"
	"game_main/core/coords"
	"game_main/tactical/combat/combatstate"
	"game_main/tactical/combat/combattypes"
	"game_main/tactical/powers/powercore"
	"game_main/tactical/squads/squadcore"
	"game_main/tactical/squads/unitdefs"
	testfx "game_main/testing"

	"github.com/bytearena/ecs"
)

// TestMain points config.AssetPath at the real resources/assets directory so
// LoadPerkDefinitions / LoadPerkBalanceConfig find the JSON when go test runs
// with CWD = this package. config.SetAssetRoot overrides the cache populated
// by core/config package init (PlayerImagePath etc.), which would otherwise
// pin the asset root to a CWD-relative fallback that doesn't exist here.
func TestMain(m *testing.M) {
	_, thisFile, _, _ := runtime.Caller(0)
	// thisFile = .../tactical/powers/perks/perks_test.go
	// repo root is four levels up.
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(thisFile))))
	config.SetAssetRoot(filepath.Join(repoRoot, "resources", "assets"))
	os.Exit(m.Run())
}

// ========================================
// Test Helpers
// ========================================

// setupTestManager creates a fully initialized EntityManager for perk tests.
func setupTestManager() *common.EntityManager {
	return testfx.NewTestEntityManager()
}

// createTestSquadWithPerks creates a squad entity and equips perks on it.
// Returns the squad's EntityID.
func createTestSquadWithPerks(manager *common.EntityManager, perkIDs ...PerkID) ecs.EntityID {
	entity := manager.World.NewEntity()
	squadID := entity.GetID()
	slotData := &PerkSlotData{PerkIDs: perkIDs}
	entity.AddComponent(PerkSlotComponent, slotData)
	return squadID
}

// setupTestBalance sets balance values for testing. Includes all perks so behavior
// tests never read zero multipliers.
func setupTestBalance() {
	PerkBalance = PerkBalanceConfig{
		// Stateless perks
		BraceForImpact:       BraceForImpactBalance{CoverBonus: 0.3},
		ExecutionersInstinct: ExecutionersInstinctBalance{HPThreshold: 0.3, CritBonus: 15},
		ShieldwallDiscipline: ShieldwallDisciplineBalance{MaxTanks: 2, PerTankReduction: 0.1},
		IsolatedPredator:     IsolatedPredatorBalance{Range: 3, DamageMult: 1.25},
		FieldMedic:           FieldMedicBalance{HealDivisor: 10},
		LastLine:             LastLineBalance{DamageMult: 1.3, HitBonus: 10},
		Cleave:               CleaveBalance{DamageMult: 0.7},
		GuardianProtocol:     GuardianProtocolBalance{RedirectFraction: 4},
		// Per-round stateful perks
		RecklessAssault:   RecklessAssaultBalance{AttackerMult: 1.3, DefenderMult: 1.2},
		Counterpunch:      CounterpunchBalance{DamageMult: 1.4},
		DeadshotsPatience: DeadshotsPatienceBalance{DamageMult: 1.5, AccuracyBonus: 20},
		AdaptiveArmor:     AdaptiveArmorBalance{MaxHits: 3, PerHitReduction: 0.1},
		Fortify:           FortifyBalance{MaxStationaryTurns: 3, PerTurnCoverBonus: 0.05},
		// Per-battle stateful perks
		Bloodlust:    BloodlustBalance{PerKillBonus: 0.15},
		OpeningSalvo: OpeningSalvoBalance{DamageMult: 1.35},
		Resolute:     ResoluteBalance{HPThreshold: 0.5},
		GrudgeBearer: GrudgeBearerBalance{MaxStacks: 2, PerStackBonus: 0.2},
	}
}

// perkRegistryLoadOnce ensures the real perkdata.json is parsed only once per
// test binary. Loop-driven from the JSON so new perks are covered automatically
// — the previous hardcoded list drifted as perks were added.
var perkRegistryLoadOnce sync.Once

// setupTestPerkRegistry populates PerkRegistry from the real perkdata.json.
// Relies on TestMain to set the asset-root env var.
func setupTestPerkRegistry() {
	perkRegistryLoadOnce.Do(func() {
		_ = LoadPerkDefinitions()
	})
}

// ========================================
// State Accessor Tests
// ========================================

func TestGetPerkState_NilMap(t *testing.T) {
	s := &PerkRoundState{}
	result := GetPerkState[*RecklessAssaultState](s, "any_perk")
	if result != nil {
		t.Errorf("Expected nil from nil map, got %v", result)
	}
}

func TestSetPerkState_LazyInit(t *testing.T) {
	s := &PerkRoundState{}
	if s.PerkState != nil {
		t.Fatal("PerkState should start nil")
	}
	SetPerkState(s, "test", &BloodlustState{KillsThisRound: 5})
	if s.PerkState == nil {
		t.Fatal("SetPerkState should lazily init map")
	}
	result := GetPerkState[*BloodlustState](s, "test")
	if result == nil || result.KillsThisRound != 5 {
		t.Errorf("Expected KillsThisRound=5, got %v", result)
	}
}

func TestGetOrInitPerkState_InitializesOnce(t *testing.T) {
	s := &PerkRoundState{}
	callCount := 0
	initFn := func() *AdaptiveArmorState {
		callCount++
		return &AdaptiveArmorState{AttackedBy: make(map[ecs.EntityID]int)}
	}

	state1 := GetOrInitPerkState(s, PerkAdaptiveArmor, initFn)
	state1.AttackedBy[42] = 3

	state2 := GetOrInitPerkState(s, PerkAdaptiveArmor, initFn)
	if callCount != 1 {
		t.Errorf("Expected initFn called once, got %d", callCount)
	}
	if state2.AttackedBy[42] != 3 {
		t.Error("Expected same state instance returned on second call")
	}
}

func TestGetBattleState_NilMap(t *testing.T) {
	s := &PerkRoundState{}
	result := GetBattleState[*OpeningSalvoState](s, PerkOpeningSalvo)
	if result != nil {
		t.Errorf("Expected nil from nil map, got %v", result)
	}
}

func TestSetBattleState_LazyInit(t *testing.T) {
	s := &PerkRoundState{}
	SetBattleState(s, PerkOpeningSalvo, &OpeningSalvoState{HasAttackedThisCombat: true})
	if s.PerkBattleState == nil {
		t.Fatal("SetBattleState should lazily init map")
	}
	result := GetBattleState[*OpeningSalvoState](s, PerkOpeningSalvo)
	if result == nil || !result.HasAttackedThisCombat {
		t.Error("Expected HasAttackedThisCombat=true")
	}
}

func TestGetOrInitBattleState_InitializesOnce(t *testing.T) {
	s := &PerkRoundState{}
	callCount := 0
	initFn := func() *GrudgeBearerState {
		callCount++
		return &GrudgeBearerState{Stacks: make(map[ecs.EntityID]int)}
	}

	state1 := GetOrInitBattleState(s, PerkGrudgeBearer, initFn)
	state1.Stacks[99] = 2

	state2 := GetOrInitBattleState(s, PerkGrudgeBearer, initFn)
	if callCount != 1 {
		t.Errorf("Expected initFn called once, got %d", callCount)
	}
	if state2.Stacks[99] != 2 {
		t.Error("Expected same state instance on second call")
	}
}

func TestGetPerkState_WrongType(t *testing.T) {
	s := &PerkRoundState{}
	SetPerkState(s, "test", &BloodlustState{KillsThisRound: 1})
	// Ask for wrong type
	result := GetPerkState[*RecklessAssaultState](s, "test")
	if result != nil {
		t.Errorf("Expected nil for wrong type, got %v", result)
	}
}

// ========================================
// Reset Logic Tests
// ========================================

func TestResetPerkRoundStateTurn_Snapshots(t *testing.T) {
	s := &PerkRoundState{
		MovedThisTurn:       true,
		AttackedThisTurn:    false,
		WasAttackedThisTurn: true,
	}

	ResetPerkRoundStateTurn(s)

	// Verify snapshots
	if !s.WasAttackedLastTurn {
		t.Error("WasAttackedLastTurn should snapshot from WasAttackedThisTurn=true")
	}
	if !s.DidNotAttackLastTurn {
		t.Error("DidNotAttackLastTurn should be true (AttackedThisTurn was false)")
	}
	if s.WasIdleLastTurn {
		t.Error("WasIdleLastTurn should be false (MovedThisTurn was true)")
	}

	// Verify per-turn flags cleared
	if s.MovedThisTurn || s.AttackedThisTurn || s.WasAttackedThisTurn {
		t.Error("Per-turn flags should be cleared after reset")
	}
}

func TestResetPerkRoundStateTurn_IdleSnapshot(t *testing.T) {
	s := &PerkRoundState{
		MovedThisTurn:       false,
		AttackedThisTurn:    false,
		WasAttackedThisTurn: false,
	}

	ResetPerkRoundStateTurn(s)

	if !s.WasIdleLastTurn {
		t.Error("WasIdleLastTurn should be true when neither moved nor attacked")
	}
	if !s.DidNotAttackLastTurn {
		t.Error("DidNotAttackLastTurn should be true")
	}
	if s.WasAttackedLastTurn {
		t.Error("WasAttackedLastTurn should be false")
	}
}

func TestResetPerkRoundStateTurn_ClearsPerkStatePreservesBattleState(t *testing.T) {
	s := &PerkRoundState{}
	SetPerkState(s, PerkBloodlust, &BloodlustState{KillsThisRound: 3})
	SetBattleState(s, PerkOpeningSalvo, &OpeningSalvoState{HasAttackedThisCombat: true})

	ResetPerkRoundStateTurn(s)

	if s.PerkState != nil {
		t.Error("PerkState should be nil after the turn reset")
	}
	// Battle state should survive
	result := GetBattleState[*OpeningSalvoState](s, PerkOpeningSalvo)
	if result == nil || !result.HasAttackedThisCombat {
		t.Error("PerkBattleState should survive the turn reset")
	}
}

// ========================================
// Equip / Unequip Tests
// ========================================

func TestEquipPerk_Success(t *testing.T) {
	manager := setupTestManager()
	setupTestPerkRegistry()

	squadID := createTestSquadWithPerks(manager)
	err := EquipPerk(squadID, PerkCounterpunch, MaxPerkSlots, manager)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !HasPerk(squadID, PerkCounterpunch, manager) {
		t.Error("Perk should be equipped after EquipPerk")
	}
}

func TestEquipPerk_AlreadyEquipped(t *testing.T) {
	manager := setupTestManager()
	setupTestPerkRegistry()

	squadID := createTestSquadWithPerks(manager, PerkCounterpunch)
	err := EquipPerk(squadID, PerkCounterpunch, MaxPerkSlots, manager)
	if err == nil {
		t.Error("Expected error when equipping already-equipped perk")
	}
}

func TestEquipPerk_SlotsFull(t *testing.T) {
	manager := setupTestManager()
	setupTestPerkRegistry()

	squadID := createTestSquadWithPerks(manager, PerkCounterpunch, PerkFortify, PerkOpeningSalvo)
	err := EquipPerk(squadID, PerkResolute, MaxPerkSlots, manager)
	if err == nil {
		t.Error("Expected error when all slots are full")
	}
}

func TestEquipPerk_ExclusionBlocks(t *testing.T) {
	manager := setupTestManager()
	setupTestPerkRegistry()

	// cleave <-> precision_strike
	squadID := createTestSquadWithPerks(manager, PerkCleave)
	err := EquipPerk(squadID, PerkPrecisionStrike, MaxPerkSlots, manager)
	if err == nil {
		t.Error("Expected error for mutually exclusive perks cleave/precision_strike")
	}

	// reckless_assault <-> stalwart
	squadID2 := createTestSquadWithPerks(manager, PerkRecklessAssault)
	err = EquipPerk(squadID2, PerkStalwart, MaxPerkSlots, manager)
	if err == nil {
		t.Error("Expected error for mutually exclusive perks reckless_assault/stalwart")
	}

	// bloodlust <-> field_medic
	squadID3 := createTestSquadWithPerks(manager, PerkBloodlust)
	err = EquipPerk(squadID3, PerkFieldMedic, MaxPerkSlots, manager)
	if err == nil {
		t.Error("Expected error for mutually exclusive perks bloodlust/field_medic")
	}
}

func TestEquipPerk_NonExclusiveAllowed(t *testing.T) {
	manager := setupTestManager()
	setupTestPerkRegistry()

	squadID := createTestSquadWithPerks(manager, PerkCounterpunch)
	err := EquipPerk(squadID, PerkFortify, MaxPerkSlots, manager)
	if err != nil {
		t.Fatalf("Expected no error for non-exclusive perks, got %v", err)
	}
}

func TestUnequipPerk_Success(t *testing.T) {
	manager := setupTestManager()

	squadID := createTestSquadWithPerks(manager, PerkCounterpunch, PerkFortify)
	err := UnequipPerk(squadID, PerkCounterpunch, manager)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if HasPerk(squadID, PerkCounterpunch, manager) {
		t.Error("Perk should be removed after UnequipPerk")
	}
	if !HasPerk(squadID, PerkFortify, manager) {
		t.Error("Other perks should remain after unequip")
	}
}

func TestUnequipPerk_NotEquipped(t *testing.T) {
	manager := setupTestManager()

	squadID := createTestSquadWithPerks(manager, PerkCounterpunch)
	err := UnequipPerk(squadID, PerkFortify, manager)
	if err == nil {
		t.Error("Expected error when unequipping perk that is not equipped")
	}
}

// ========================================
// Stateful Perk Lifecycle Tests
// ========================================

func TestRecklessAssault_Lifecycle(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{}
	const owner, enemy = ecs.EntityID(1), ecs.EntityID(2)
	b := &RecklessAssaultBehavior{}
	ctx := &HookContext{RoundState: s, SquadID: owner}

	// Before attacking: not vulnerable
	defMods0 := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	b.DefenderDamageMod(ctx, defMods0)
	if defMods0.DamageMultiplier != 1.0 {
		t.Errorf("Expected 1.0 when not vulnerable, got %v", defMods0.DamageMultiplier)
	}

	// The damage modifier boosts damage and changes no state
	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	b.AttackerDamageMod(ctx, mods)
	if mods.DamageMultiplier != 1.3 {
		t.Errorf("Expected 1.3 attack mult, got %v", mods.DamageMultiplier)
	}
	if state := GetPerkState[*RecklessAssaultState](s, PerkRecklessAssault); state != nil && state.Vulnerable {
		t.Error("a modifier hook must not change perk state")
	}

	// The counterattack that answers the owner's attack already hits harder
	counterMods := &combattypes.DamageModifiers{DamageMultiplier: 1.0, IsCounterattack: true}
	b.DefenderDamageMod(ctx, counterMods)
	if counterMods.DamageMultiplier != 1.2 {
		t.Errorf("Expected 1.2 on the answering counterattack, got %v", counterMods.DamageMultiplier)
	}

	// Being attacked does not make the owner vulnerable
	b.AttackResolved(&HookContext{RoundState: s, SquadID: owner, AttackerSquadID: enemy, DefenderSquadID: owner})
	if state := GetPerkState[*RecklessAssaultState](s, PerkRecklessAssault); state != nil && state.Vulnerable {
		t.Error("being attacked should not set vulnerability")
	}

	// The owner's own attack does, and it lasts into the enemy turn
	b.AttackResolved(&HookContext{RoundState: s, SquadID: owner, AttackerSquadID: owner, DefenderSquadID: enemy})
	defMods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	b.DefenderDamageMod(ctx, defMods)
	if defMods.DamageMultiplier != 1.2 {
		t.Errorf("Expected 1.2 defender mult when vulnerable, got %v", defMods.DamageMultiplier)
	}

	// The owner's next turn start clears it
	ResetPerkRoundStateTurn(s)
	defMods2 := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	b.DefenderDamageMod(ctx, defMods2)
	if defMods2.DamageMultiplier != 1.0 {
		t.Errorf("Expected 1.0 after the next turn start, got %v", defMods2.DamageMultiplier)
	}
}

func TestCounterpunch_ArmFireReset(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{
		WasAttackedLastTurn:  true,
		DidNotAttackLastTurn: true,
	}
	const owner, enemy = ecs.EntityID(1), ecs.EntityID(2)
	b := &CounterpunchBehavior{}
	ctx := &HookContext{RoundState: s, SquadID: owner}

	// TurnStart should arm
	b.TurnStart(ctx)
	state := GetPerkState[*CounterpunchState](s, PerkCounterpunch)
	if state == nil || !state.Ready {
		t.Fatal("Counterpunch should be armed when attacked last turn and did not attack")
	}

	// Every hit of the squad's attack gets the bonus (bug C9: it used to be
	// spent by the first unit's first hit)
	for hit := 1; hit <= 3; hit++ {
		mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
		b.AttackerDamageMod(ctx, mods)
		if mods.DamageMultiplier != 1.4 {
			t.Errorf("hit %d: expected 1.4 damage mult, got %v", hit, mods.DamageMultiplier)
		}
	}

	// A counterattack neither uses nor spends it
	counter := &combattypes.DamageModifiers{DamageMultiplier: 1.0, IsCounterattack: true}
	b.AttackerDamageMod(ctx, counter)
	if counter.DamageMultiplier != 1.0 {
		t.Errorf("counterattack got the bonus: %v", counter.DamageMultiplier)
	}
	b.AttackResolved(&HookContext{RoundState: s, SquadID: owner, AttackerSquadID: enemy, DefenderSquadID: owner})
	if !state.Ready {
		t.Error("being attacked spent the bonus")
	}

	// The squad's own attack spends it
	b.AttackResolved(&HookContext{RoundState: s, SquadID: owner, AttackerSquadID: owner, DefenderSquadID: enemy})
	if state.Ready {
		t.Error("Counterpunch should be disarmed after the squad's attack")
	}
	mods2 := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	b.AttackerDamageMod(ctx, mods2)
	if mods2.DamageMultiplier != 1.0 {
		t.Errorf("Expected 1.0 damage mult after disarm, got %v", mods2.DamageMultiplier)
	}
}

func TestCounterpunch_NotArmedWhenNotAttacked(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{
		WasAttackedLastTurn:  false,
		DidNotAttackLastTurn: true,
	}

	ctx := &HookContext{RoundState: s}
	(&CounterpunchBehavior{}).TurnStart(ctx)

	state := GetPerkState[*CounterpunchState](s, PerkCounterpunch)
	if state != nil && state.Ready {
		t.Error("Counterpunch should NOT be armed when not attacked last turn")
	}
}

func TestFortify_StationaryAccumulation(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{MovedThisTurn: false}

	ctx := &HookContext{RoundState: s}

	// Three consecutive stationary turns
	(&FortifyBehavior{}).TurnStart(ctx)
	if s.TurnsStationary != 1 {
		t.Errorf("Expected TurnsStationary=1, got %d", s.TurnsStationary)
	}
	(&FortifyBehavior{}).TurnStart(ctx)
	if s.TurnsStationary != 2 {
		t.Errorf("Expected TurnsStationary=2, got %d", s.TurnsStationary)
	}
	(&FortifyBehavior{}).TurnStart(ctx)
	if s.TurnsStationary != 3 {
		t.Errorf("Expected TurnsStationary=3 (max), got %d", s.TurnsStationary)
	}
	// Should cap at max
	(&FortifyBehavior{}).TurnStart(ctx)
	if s.TurnsStationary != 3 {
		t.Errorf("Expected TurnsStationary to cap at 3, got %d", s.TurnsStationary)
	}

	// Movement resets
	s.MovedThisTurn = true
	(&FortifyBehavior{}).TurnStart(ctx)
	if s.TurnsStationary != 0 {
		t.Errorf("Expected TurnsStationary=0 after movement, got %d", s.TurnsStationary)
	}
}

func TestFortify_CoverMod(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{TurnsStationary: 2}
	ctx := &HookContext{RoundState: s}

	cover := &combattypes.CoverBreakdown{TotalReduction: 0.1}
	(&FortifyBehavior{}).DefenderCoverMod(ctx, cover)

	expected := 0.1 + 2*0.05 // 0.2
	if cover.TotalReduction != expected {
		t.Errorf("Expected cover %.2f, got %.2f", expected, cover.TotalReduction)
	}
}

func TestBloodlust_KillTracking(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{}
	ctx := &HookContext{RoundState: s}

	// Track kills
	(&BloodlustBehavior{}).AttackerPostDamage(ctx, 10, true)
	(&BloodlustBehavior{}).AttackerPostDamage(ctx, 10, true)
	(&BloodlustBehavior{}).AttackerPostDamage(ctx, 10, false) // not a kill

	state := GetPerkState[*BloodlustState](s, PerkBloodlust)
	if state == nil || state.KillsThisRound != 2 {
		t.Errorf("Expected 2 kills tracked, got %v", state)
	}

	// Damage bonus should stack
	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	(&BloodlustBehavior{}).AttackerDamageMod(ctx, mods)
	expected := 1.0 + 2*0.15 // 1.3
	if mods.DamageMultiplier != expected {
		t.Errorf("Expected %.2f damage mult, got %.2f", expected, mods.DamageMultiplier)
	}
}

func TestAdaptiveArmor_StackingReduction(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{}
	const owner, enemy = ecs.EntityID(1), ecs.EntityID(42)
	b := &AdaptiveArmorBehavior{}
	hit := &HookContext{RoundState: s, SquadID: owner, AttackerSquadID: enemy, DefenderSquadID: owner}
	resolved := &HookContext{RoundState: s, SquadID: owner, AttackerSquadID: enemy, DefenderSquadID: owner}

	// Reduction grows per squad attack, and is the same for every hit of one
	// attack (bug C9: it used to grow per hit and cap inside a single attack).
	for attack, want := range []float64{1.0, 0.9, 1.0 - 2*0.1} {
		for h := 0; h < 3; h++ {
			mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
			b.DefenderDamageMod(hit, mods)
			if mods.DamageMultiplier != want {
				t.Errorf("attack %d hit %d: expected %.2f, got %v", attack+1, h+1, want, mods.DamageMultiplier)
			}
		}
		b.AttackResolved(resolved)
	}

	// The owner's own attacks do not count against it
	before := GetPerkState[*AdaptiveArmorState](s, PerkAdaptiveArmor).AttackedBy[enemy]
	b.AttackResolved(&HookContext{RoundState: s, SquadID: owner, AttackerSquadID: owner, DefenderSquadID: enemy})
	if got := GetPerkState[*AdaptiveArmorState](s, PerkAdaptiveArmor).AttackedBy[enemy]; got != before {
		t.Errorf("owner's attack changed the count: %d -> %d", before, got)
	}
}

func TestOpeningSalvo_FirstAttackOnly(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{}
	const owner, enemy = ecs.EntityID(1), ecs.EntityID(2)
	b := &OpeningSalvoBehavior{}
	ctx := &HookContext{RoundState: s, SquadID: owner}

	// Every hit of the first attack gets the bonus
	for hit := 1; hit <= 3; hit++ {
		mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
		b.AttackerDamageMod(ctx, mods)
		if mods.DamageMultiplier != 1.35 {
			t.Errorf("first attack, hit %d: expected 1.35, got %v", hit, mods.DamageMultiplier)
		}
	}

	// Being attacked first does not spend it
	b.AttackResolved(&HookContext{RoundState: s, SquadID: owner, AttackerSquadID: enemy, DefenderSquadID: owner})
	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	b.AttackerDamageMod(ctx, mods)
	if mods.DamageMultiplier != 1.35 {
		t.Errorf("bonus lost by being attacked: %v", mods.DamageMultiplier)
	}

	// Second attack: no bonus
	b.AttackResolved(&HookContext{RoundState: s, SquadID: owner, AttackerSquadID: owner, DefenderSquadID: enemy})
	mods2 := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	b.AttackerDamageMod(ctx, mods2)
	if mods2.DamageMultiplier != 1.0 {
		t.Errorf("Expected 1.0 on second attack, got %v", mods2.DamageMultiplier)
	}
}

func TestOpeningSalvo_IgnoresCounterattack(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{}
	ctx := &HookContext{RoundState: s}

	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0, IsCounterattack: true}
	(&OpeningSalvoBehavior{}).AttackerDamageMod(ctx, mods)
	if mods.DamageMultiplier != 1.0 {
		t.Error("Opening Salvo should not trigger on counterattacks")
	}
}

// ========================================
// Stalwart Counter Tests
// ========================================

func TestStalwart_FullDamageCounterWhenStationary(t *testing.T) {
	s := &PerkRoundState{MovedThisTurn: false}
	ctx := &HookContext{RoundState: s}

	mods := &combattypes.DamageModifiers{DamageMultiplier: 0.5} // Default counter penalty
	skipCounter := (&StalwartBehavior{}).CounterMod(ctx, mods)

	if skipCounter {
		t.Error("Stalwart should not skip counter")
	}
	if mods.DamageMultiplier != 1.0 {
		t.Errorf("Expected 1.0 counter damage when stationary, got %v", mods.DamageMultiplier)
	}
}

func TestStalwart_NoEffectWhenMoved(t *testing.T) {
	s := &PerkRoundState{MovedThisTurn: true}
	ctx := &HookContext{RoundState: s}

	mods := &combattypes.DamageModifiers{DamageMultiplier: 0.5}
	(&StalwartBehavior{}).CounterMod(ctx, mods)

	if mods.DamageMultiplier != 0.5 {
		t.Errorf("Stalwart should not modify counter when moved, got %v", mods.DamageMultiplier)
	}
}

// ========================================
// Logger Tests
// ========================================

func TestPerkLogger_CalledOnActivation(t *testing.T) {
	var logged []string
	logger := powercore.LoggerFunc(func(source string, squadID ecs.EntityID, message string) {
		logged = append(logged, source+":"+message)
	})
	ctx := &HookContext{PowerContext: powercore.PowerContext{Logger: logger}}

	ctx.LogPerk("test_perk", 1, "test message")
	if len(logged) != 1 || logged[0] != "test_perk:test message" {
		t.Errorf("Expected logger to be called, got %v", logged)
	}
}

func TestPerkLogger_NilSafe(t *testing.T) {
	ctx := &HookContext{} // no Logger set
	// Should not panic
	ctx.LogPerk("test_perk", 1, "test message")
}

// ========================================
// forEachPerkBehavior Tests
// ========================================

func TestForEachPerkBehavior_IteratesAll(t *testing.T) {
	manager := setupTestManager()
	squadID := createTestSquadWithPerks(manager, PerkCounterpunch, PerkBloodlust)

	count := 0
	forEachPerkBehavior(squadID, manager, func(behavior PerkBehavior) bool {
		count++
		return true
	})

	if count != 2 {
		t.Errorf("Expected 2 behaviors, got %d", count)
	}
}

func TestForEachPerkBehavior_EarlyExit(t *testing.T) {
	manager := setupTestManager()
	squadID := createTestSquadWithPerks(manager, PerkCounterpunch, PerkBloodlust, PerkFortify)

	count := 0
	forEachPerkBehavior(squadID, manager, func(behavior PerkBehavior) bool {
		count++
		return false // stop after first
	})

	if count != 1 {
		t.Errorf("Expected early exit after 1, got %d iterations", count)
	}
}

// ========================================
// Integration: InitializeRoundState / CleanupRoundState
// ========================================

func TestInitializeAndCleanupRoundState(t *testing.T) {
	manager := setupTestManager()
	squadID := createTestSquadWithPerks(manager, PerkCounterpunch)

	// Before init: no round state
	if GetRoundState(squadID, manager) != nil {
		t.Error("Expected no round state before initialization")
	}

	// Initialize
	InitializeRoundState(squadID, manager)
	rs := GetRoundState(squadID, manager)
	if rs == nil {
		t.Fatal("Expected round state after initialization")
	}

	// Cleanup
	CleanupRoundState(squadID, manager)
	if GetRoundState(squadID, manager) != nil {
		t.Error("Expected no round state after cleanup")
	}
}

func TestHasAnyPerks(t *testing.T) {
	manager := setupTestManager()

	emptySquadID := createTestSquadWithPerks(manager)
	if HasAnyPerks(emptySquadID, manager) {
		t.Error("Expected false for squad with no perks")
	}

	perkSquadID := createTestSquadWithPerks(manager, PerkCounterpunch)
	if !HasAnyPerks(perkSquadID, manager) {
		t.Error("Expected true for squad with perks")
	}
}

// ========================================
// Multi-Perk Interaction Tests
// ========================================

func TestMultiPerk_BloodlustPlusOpeningSalvo(t *testing.T) {
	// A squad with both Bloodlust and Opening Salvo.
	// First attack should get both bonuses (Opening Salvo + Bloodlust if kills exist).
	setupTestBalance()
	manager := setupTestManager()

	squadID := createTestSquadWithPerks(manager, PerkBloodlust, PerkOpeningSalvo)
	InitializeRoundState(squadID, manager)

	rs := GetRoundState(squadID, manager)
	if rs == nil {
		t.Fatal("Expected round state")
	}

	// Simulate a kill first to arm bloodlust
	bloodlustCtx := &HookContext{RoundState: rs, AttackerSquadID: squadID}
	(&BloodlustBehavior{}).AttackerPostDamage(bloodlustCtx, 20, true) // 1 kill

	// Now run AttackerDamageMod hooks through the pipeline for both perks
	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	ctx := &HookContext{
		RoundState: rs,
		AttackerID: 100, DefenderID: 200,
		AttackerSquadID: squadID, DefenderSquadID: ecs.EntityID(999),
	}

	// Run hooks manually like the runner does
	forEachPerkBehavior(squadID, manager, func(behavior PerkBehavior) bool {
		behavior.AttackerDamageMod(ctx, mods)
		return true
	})

	// Bloodlust: 1 kill -> 1.0 + 0.15 = 1.15
	// Opening Salvo: * 1.35
	// Combined: 1.15 * 1.35 = 1.5525
	expected := (1.0 + 1*0.15) * 1.35
	if mods.DamageMultiplier != expected {
		t.Errorf("Expected combined mult %.4f (Bloodlust+OpeningSalvo), got %.4f", expected, mods.DamageMultiplier)
	}
}

func TestMultiPerk_CounterpunchPlusGrudgeBearer(t *testing.T) {
	// A squad with Counterpunch and Grudge Bearer.
	// Attacked last turn -> Counterpunch armed -> attack should stack both bonuses.
	setupTestBalance()
	manager := setupTestManager()

	squadID := createTestSquadWithPerks(manager, PerkCounterpunch, PerkGrudgeBearer)
	InitializeRoundState(squadID, manager)

	rs := GetRoundState(squadID, manager)

	// Set up Counterpunch: attacked last turn, did not attack
	rs.WasAttackedLastTurn = true
	rs.DidNotAttackLastTurn = true
	(&CounterpunchBehavior{}).TurnStart(&HookContext{RoundState: rs})

	// Set up Grudge Bearer: enemy squad 50 damaged us twice
	enemySquadID := ecs.EntityID(50)
	SetBattleState(rs, PerkGrudgeBearer, &GrudgeBearerState{
		Stacks: map[ecs.EntityID]int{enemySquadID: 2},
	})

	// Run combined damage mod hooks
	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	ctx := &HookContext{
		RoundState: rs,
		AttackerID: 100, DefenderID: 200,
		AttackerSquadID: squadID, DefenderSquadID: enemySquadID,
	}

	forEachPerkBehavior(squadID, manager, func(behavior PerkBehavior) bool {
		behavior.AttackerDamageMod(ctx, mods)
		return true
	})

	// Counterpunch: * 1.4
	// Grudge Bearer: 2 stacks -> * (1 + 2*0.2) = * 1.4
	// Combined: 1.4 * 1.4 = 1.96
	expected := 1.4 * 1.4
	diff := mods.DamageMultiplier - expected
	if diff > 0.0001 || diff < -0.0001 {
		t.Errorf("Expected combined mult ~%.4f (Counterpunch+GrudgeBearer), got %.4f", expected, mods.DamageMultiplier)
	}

	// Counterpunch is spent when the squad's attack resolves, not by a hit
	cpState := GetPerkState[*CounterpunchState](rs, PerkCounterpunch)
	if !cpState.Ready {
		t.Error("Counterpunch was spent by a damage modifier call")
	}
	resolved := &HookContext{RoundState: rs, SquadID: squadID, AttackerSquadID: squadID, DefenderSquadID: enemySquadID}
	forEachPerkBehavior(squadID, manager, func(behavior PerkBehavior) bool {
		behavior.AttackResolved(resolved)
		return true
	})
	if cpState.Ready {
		t.Error("Counterpunch should be disarmed after the squad's attack resolves")
	}
}

func TestMultiPerk_ExclusionPreventsCleaveAndPrecisionStrike(t *testing.T) {
	// Verify that the exclusion system prevents both from being equipped
	// on the same squad through the EquipPerk path.
	manager := setupTestManager()
	setupTestPerkRegistry()

	squadID := createTestSquadWithPerks(manager)
	err := EquipPerk(squadID, PerkCleave, MaxPerkSlots, manager)
	if err != nil {
		t.Fatal(err)
	}
	err = EquipPerk(squadID, PerkPrecisionStrike, MaxPerkSlots, manager)
	if err == nil {
		t.Error("Should not be able to equip both Cleave and Precision Strike")
	}

	// Reverse order should also fail
	squadID2 := createTestSquadWithPerks(manager)
	err = EquipPerk(squadID2, PerkPrecisionStrike, MaxPerkSlots, manager)
	if err != nil {
		t.Fatal(err)
	}
	err = EquipPerk(squadID2, PerkCleave, MaxPerkSlots, manager)
	if err == nil {
		t.Error("Should not be able to equip both Precision Strike and Cleave")
	}
}

// ========================================
// Balance Config Validation Tests
// ========================================

func TestValidatePerkBalance_ZeroMultipliersWarn(t *testing.T) {
	cfg := &PerkBalanceConfig{} // All zero values — every field should produce an error
	errs := powercore.ValidateBalanceRanges(cfg)
	if len(errs) == 0 {
		t.Error("expected validation errors for zero-valued config, got none")
	}
}

func TestValidatePerkBalance_ValidConfig(t *testing.T) {
	cfg := &PerkBalanceConfig{
		BraceForImpact:       BraceForImpactBalance{CoverBonus: 0.15},
		ExecutionersInstinct: ExecutionersInstinctBalance{HPThreshold: 0.3, CritBonus: 25},
		ShieldwallDiscipline: ShieldwallDisciplineBalance{MaxTanks: 3, PerTankReduction: 0.05},
		IsolatedPredator:     IsolatedPredatorBalance{Range: 3, DamageMult: 1.25},
		FieldMedic:           FieldMedicBalance{HealDivisor: 10},
		LastLine:             LastLineBalance{DamageMult: 1.2, HitBonus: 20},
		Cleave:               CleaveBalance{DamageMult: 0.7},
		GuardianProtocol:     GuardianProtocolBalance{RedirectFraction: 4},
		RecklessAssault:      RecklessAssaultBalance{AttackerMult: 1.3, DefenderMult: 1.2},
		Fortify:              FortifyBalance{MaxStationaryTurns: 3, PerTurnCoverBonus: 0.05},
		Counterpunch:         CounterpunchBalance{DamageMult: 1.4},
		DeadshotsPatience:    DeadshotsPatienceBalance{DamageMult: 1.5, AccuracyBonus: 20},
		AdaptiveArmor:        AdaptiveArmorBalance{MaxHits: 3, PerHitReduction: 0.1},
		Bloodlust:            BloodlustBalance{PerKillBonus: 0.15},
		OpeningSalvo:         OpeningSalvoBalance{DamageMult: 1.35},
		Resolute:             ResoluteBalance{HPThreshold: 0.5},
		GrudgeBearer:         GrudgeBearerBalance{MaxStacks: 2, PerStackBonus: 0.2},
	}
	if errs := powercore.ValidateBalanceRanges(cfg); len(errs) != 0 {
		t.Errorf("expected no errors for valid config, got: %v", errs)
	}
}

func TestPerkBalanceConfig_ZeroFieldsAreDetectable(t *testing.T) {
	// A config loaded from empty JSON would have all zero values.
	// Verify that behaviors using zero balance values produce no-op results
	// (no damage multiplied by zero, no panics).
	setupTestBalance()

	// Zero out one specific field to test
	savedMult := PerkBalance.RecklessAssault.AttackerMult
	PerkBalance.RecklessAssault.AttackerMult = 0
	defer func() { PerkBalance.RecklessAssault.AttackerMult = savedMult }()

	s := &PerkRoundState{}
	ctx := &HookContext{RoundState: s}

	// Should multiply by 0, producing 0 damage — detectable as a bug
	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	(&RecklessAssaultBehavior{}).AttackerDamageMod(ctx, mods)
	if mods.DamageMultiplier != 0.0 {
		t.Errorf("Expected 0.0 with zero balance mult, got %v", mods.DamageMultiplier)
	}
}

// ========================================
// Cleave Behavior Tests
// ========================================

func TestCleave_TargetOverride_NonMeleeReturnsDefaults(t *testing.T) {
	setupTestBalance()
	manager := setupTestManager()
	// AttackerID 0 has no TargetRowComponent → targetData == nil → returns defaultTargets unchanged
	defaults := []ecs.EntityID{42}
	ctx := &HookContext{PowerContext: powercore.PowerContext{Manager: manager}, AttackerID: 0}
	result := (&CleaveBehavior{}).TargetOverride(ctx, defaults)
	if len(result) != 1 || result[0] != 42 {
		t.Errorf("expected default targets returned, got %v", result)
	}
}

func TestCleave_AttackerDamageMod_NonMeleeNoChange(t *testing.T) {
	setupTestBalance()
	manager := setupTestManager()
	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	ctx := &HookContext{PowerContext: powercore.PowerContext{Manager: manager}, AttackerID: 0} // no TargetRowComponent
	(&CleaveBehavior{}).AttackerDamageMod(ctx, mods)
	if mods.DamageMultiplier != 1.0 {
		t.Errorf("expected multiplier unchanged at 1.0, got %v", mods.DamageMultiplier)
	}
}

func TestCleave_AttackerDamageMod_MeleeRowAppliesMult(t *testing.T) {
	setupTestBalance()
	manager := setupTestManager()
	attacker := manager.World.NewEntity()
	attacker.AddComponent(squadcore.TargetRowComponent, &squadcore.TargetRowData{
		AttackType: unitdefs.AttackTypeMeleeRow,
	})
	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	ctx := &HookContext{PowerContext: powercore.PowerContext{Manager: manager}, AttackerID: attacker.GetID()}
	(&CleaveBehavior{}).AttackerDamageMod(ctx, mods)
	if mods.DamageMultiplier != PerkBalance.Cleave.DamageMult {
		t.Errorf("expected DamageMultiplier=%v, got %v", PerkBalance.Cleave.DamageMult, mods.DamageMultiplier)
	}
}

// ========================================
// GuardianProtocol Behavior Tests
// ========================================

func TestGuardianProtocol_NoPosition_NoRedirect(t *testing.T) {
	setupTestBalance()
	manager := setupTestManager()
	// Squad with no PositionComponent → defenderPos == nil → immediate no-op return
	squad := manager.World.NewEntity()
	ctx := &HookContext{
		PowerContext: powercore.PowerContext{Manager: manager},
		SquadID:      squad.GetID(),
		DamageAmount: 100,
	}
	reducedDmg, redirectTarget, redirectAmt := (&GuardianProtocolBehavior{}).DamageRedirect(ctx)
	if reducedDmg != 100 || redirectTarget != 0 || redirectAmt != 0 {
		t.Errorf("expected no redirect, got (%d, %v, %d)", reducedDmg, redirectTarget, redirectAmt)
	}
}

func TestGuardianProtocol_NoFriendlySquad_NoRedirect(t *testing.T) {
	setupTestBalance()
	manager := setupTestManager()
	// CreateEmptySquad adds PositionComponent; no FactionMembershipComponent → ForEachFriendlySquad no-ops
	defenderSquadID := squadcore.CreateEmptySquad(manager, "Defender")
	ctx := &HookContext{
		PowerContext: powercore.PowerContext{Manager: manager},
		SquadID:      defenderSquadID,
		DamageAmount: 100,
	}
	reducedDmg, redirectTarget, redirectAmt := (&GuardianProtocolBehavior{}).DamageRedirect(ctx)
	if reducedDmg != 100 || redirectTarget != 0 || redirectAmt != 0 {
		t.Errorf("expected no redirect, got (%d, %v, %d)", reducedDmg, redirectTarget, redirectAmt)
	}
}

func TestGuardianProtocol_AdjacentTankRedirects(t *testing.T) {
	setupTestBalance()
	manager := setupTestManager()

	defenderSquadID := squadcore.CreateEmptySquad(manager, "Defender")
	guardianSquadID := squadcore.CreateEmptySquad(manager, "Guardian")

	// Both squads in the same faction so ForEachFriendlySquad finds the guardian
	factionID := ecs.EntityID(999)
	defenderEntity := manager.FindEntityByID(defenderSquadID)
	defenderEntity.AddComponent(combatstate.FactionMembershipComponent, &combatstate.CombatFactionData{FactionID: factionID})
	guardianEntity := manager.FindEntityByID(guardianSquadID)
	guardianEntity.AddComponent(combatstate.FactionMembershipComponent, &combatstate.CombatFactionData{FactionID: factionID})

	// Guardian squad has the perk
	guardianEntity.AddComponent(PerkSlotComponent, &PerkSlotData{PerkIDs: []PerkID{PerkGuardianProtocol}})

	// Defender (5,5), guardian (5,6) → Chebyshev distance = 1 (adjacent)
	defenderPos := common.GetComponentTypeByID[*coords.LogicalPosition](manager, defenderSquadID, common.PositionComponent)
	defenderPos.X, defenderPos.Y = 5, 5
	guardianPos := common.GetComponentTypeByID[*coords.LogicalPosition](manager, guardianSquadID, common.PositionComponent)
	guardianPos.X, guardianPos.Y = 5, 6

	// Tank unit in guardian squad
	tankEntity := manager.World.NewEntity()
	tankID := tankEntity.GetID()
	tankEntity.AddComponent(squadcore.SquadMemberComponent, &squadcore.SquadMemberData{SquadID: guardianSquadID})
	tankEntity.AddComponent(squadcore.UnitRoleComponent, &squadcore.UnitRoleData{Role: unitdefs.RoleTank})
	tankEntity.AddComponent(common.AttributeComponent, &common.Attributes{CurrentHealth: 100})

	ctx := &HookContext{
		PowerContext: powercore.PowerContext{Manager: manager},
		SquadID:      defenderSquadID,
		DamageAmount: 40,
	}
	reducedDmg, redirectTarget, redirectAmt := (&GuardianProtocolBehavior{}).DamageRedirect(ctx)
	// RedirectFraction=4: guardianDmg = 40/4 = 10, reducedDmg = 40-10 = 30
	if reducedDmg != 30 {
		t.Errorf("expected reducedDmg=30, got %d", reducedDmg)
	}
	if redirectTarget != tankID {
		t.Errorf("expected redirectTarget=%d, got %d", tankID, redirectTarget)
	}
	if redirectAmt != 10 {
		t.Errorf("expected redirectAmt=10, got %d", redirectAmt)
	}
}

// ========================================
// HitModifier Sign-Convention Tests
// ========================================
//
// combattypes.DamageModifiers.HitModifier is "subtracted from attacker's hit
// threshold. Positive = penalty; negative = accuracy bonus." Perks that grant
// accuracy bonuses encode them by SUBTRACTING a positive HitBonus from
// HitModifier. These tests lock in that direction so a future refactor that
// flips the sign fails loudly instead of silently nerfing accuracy.

func TestLastLine_HitModifierIsAccuracyBonus(t *testing.T) {
	setupTestBalance()
	manager := setupTestManager()

	// One squad in a faction with no allies → LastLine triggers.
	attackerSquadID := squadcore.CreateEmptySquad(manager, "Attacker")
	factionID := ecs.EntityID(777)
	attackerEntity := manager.FindEntityByID(attackerSquadID)
	attackerEntity.AddComponent(combatstate.FactionMembershipComponent, &combatstate.CombatFactionData{FactionID: factionID})

	mods := &combattypes.DamageModifiers{HitModifier: 0, DamageMultiplier: 1.0}
	ctx := &HookContext{
		PowerContext:    powercore.PowerContext{Manager: manager},
		AttackerSquadID: attackerSquadID,
	}
	(&LastLineBehavior{}).AttackerDamageMod(ctx, mods)

	expected := -PerkBalance.LastLine.HitBonus
	if mods.HitModifier != expected {
		t.Errorf("LastLine HitModifier should be negative (accuracy bonus): expected %d, got %d", expected, mods.HitModifier)
	}
}

func TestDeadshotsPatience_HitModifierIsAccuracyBonus(t *testing.T) {
	setupTestBalance()
	manager := setupTestManager()

	// Arm the perk: WasIdleLastTurn=true → TurnStart sets DeadshotState.Ready=true.
	state := &PerkRoundState{WasIdleLastTurn: true}

	// Ranged attacker so the perk's attack-type filter passes.
	attacker := manager.World.NewEntity()
	attacker.AddComponent(squadcore.TargetRowComponent, &squadcore.TargetRowData{
		AttackType: unitdefs.AttackTypeRanged,
	})

	ctx := &HookContext{
		PowerContext: powercore.PowerContext{Manager: manager},
		AttackerID:   attacker.GetID(),
		RoundState:   state,
	}
	behavior := &DeadshotsPatienceBehavior{}
	behavior.TurnStart(ctx)

	mods := &combattypes.DamageModifiers{HitModifier: 0, DamageMultiplier: 1.0}
	behavior.AttackerDamageMod(ctx, mods)

	expected := -PerkBalance.DeadshotsPatience.AccuracyBonus
	if mods.HitModifier != expected {
		t.Errorf("DeadshotsPatience HitModifier should be negative (accuracy bonus): expected %d, got %d", expected, mods.HitModifier)
	}
}

// ========================================
// Prevention Tests
// ========================================

// TestNoOrphanPerks fails if any perk has a JSON definition without a
// registered behavior (or vice versa). Mirrors the boot-time
// reportCoverage("perk", ValidateHookCoverage()) guard so drift is caught at
// pre-merge time, not just at startup.
func TestNoOrphanPerks(t *testing.T) {
	setupTestPerkRegistry()
	if errs := ValidateHookCoverage(); len(errs) != 0 {
		for _, e := range errs {
			t.Error(e)
		}
	}
}

// perksWithoutBalanceConfig lists PerkIDs that intentionally have no entry in
// PerkBalanceConfig because their behavior has no tunable values (e.g. perks
// that flip a single boolean modifier). New perks without balance fields must
// be added here intentionally — the absence of a balance config is otherwise
// indistinguishable from a forgotten one.
var perksWithoutBalanceConfig = map[PerkID]bool{
	PerkVigilance:       true, // SkipCrit = true (no tunable)
	PerkRiposte:         true, // HitModifier = 0 (no tunable)
	PerkStalwart:        true, // DamageMultiplier = 1.0 (no tunable)
	PerkPrecisionStrike: true, // targeting-only (no tunable)
}

// TestPerkID_HasBalanceConfigField asserts every PerkID constant has a
// corresponding non-zero PerkBalanceConfig field after the real JSON loads.
// Reflection-based so it survives renames; the allowlist above is the
// explicit exception list.
func TestPerkID_HasBalanceConfigField(t *testing.T) {
	setupTestPerkRegistry()
	if err := LoadPerkBalanceConfig(); err != nil {
		t.Fatalf("LoadPerkBalanceConfig: %v", err)
	}

	// PerkID → expected PerkBalanceConfig field name. Field names follow the
	// PerkID const naming (PerkBraceForImpact → BraceForImpact). Perks with no
	// tunables go in perksWithoutBalanceConfig instead of this map.
	expected := map[PerkID]string{
		PerkBraceForImpact:       "BraceForImpact",
		PerkExecutionersInstinct: "ExecutionersInstinct",
		PerkShieldwallDiscipline: "ShieldwallDiscipline",
		PerkIsolatedPredator:     "IsolatedPredator",
		PerkFieldMedic:           "FieldMedic",
		PerkLastLine:             "LastLine",
		PerkCleave:               "Cleave",
		PerkGuardianProtocol:     "GuardianProtocol",
		PerkRecklessAssault:      "RecklessAssault",
		PerkFortify:              "Fortify",
		PerkCounterpunch:         "Counterpunch",
		PerkDeadshotsPatience:    "DeadshotsPatience",
		PerkAdaptiveArmor:        "AdaptiveArmor",
		PerkBloodlust:            "Bloodlust",
		PerkOpeningSalvo:         "OpeningSalvo",
		PerkResolute:             "Resolute",
		PerkGrudgeBearer:         "GrudgeBearer",
	}

	cfg := reflect.ValueOf(PerkBalance)
	zero := reflect.New(cfg.Type()).Elem()

	for id, fieldName := range expected {
		field := cfg.FieldByName(fieldName)
		if !field.IsValid() {
			t.Errorf("perk %q expects PerkBalanceConfig field %q but it does not exist", id, fieldName)
			continue
		}
		zeroField := zero.FieldByName(fieldName)
		if reflect.DeepEqual(field.Interface(), zeroField.Interface()) {
			t.Errorf("perk %q PerkBalanceConfig.%s is zero — JSON config missing or all fields zero", id, fieldName)
		}
	}

	// Also assert that every PerkID in perkBehaviorImpls is accounted for in
	// expected OR perksWithoutBalanceConfig. Catches the case where a new perk
	// is added but the test mapping isn't updated.
	for id := range perkBehaviorImpls {
		if _, ok := expected[id]; !ok && !perksWithoutBalanceConfig[id] {
			t.Errorf("perk %q has a registered behavior but no entry in this test's expected map or perksWithoutBalanceConfig allowlist", id)
		}
	}
}

// Bug C9: Grudge Bearer used to gain a stack per hit and cap inside one attack.
func TestGrudgeBearer_OneStackPerAttack(t *testing.T) {
	setupTestBalance()
	s := &PerkRoundState{}
	const owner, enemy = ecs.EntityID(1), ecs.EntityID(2)
	b := &GrudgeBearerBehavior{}

	hurt := &HookContext{RoundState: s, SquadID: owner, AttackerSquadID: enemy, DefenderSquadID: owner}
	resolved := &HookContext{RoundState: s, SquadID: owner, AttackerSquadID: enemy, DefenderSquadID: owner}

	for attack := 1; attack <= 2; attack++ {
		for hit := 0; hit < 4; hit++ {
			b.DefenderPostDamage(hurt, 5, false)
		}
		if got := GetBattleState[*GrudgeBearerState](s, PerkGrudgeBearer).Stacks[enemy]; got != attack-1 {
			t.Errorf("attack %d: stacks changed mid-exchange to %d", attack, got)
		}
		b.AttackResolved(resolved)
		if got := GetBattleState[*GrudgeBearerState](s, PerkGrudgeBearer).Stacks[enemy]; got != attack {
			t.Errorf("after attack %d: stacks = %d, want %d", attack, got, attack)
		}
	}

	// An exchange in which the enemy dealt no damage adds nothing
	b.DefenderPostDamage(hurt, 0, false)
	b.AttackResolved(resolved)
	if got := GetBattleState[*GrudgeBearerState](s, PerkGrudgeBearer).Stacks[enemy]; got != 2 {
		t.Errorf("stacks after a harmless exchange = %d, want 2", got)
	}
}

// Bug C1: state armed at turn start must still be there when the squad attacks.
// It used to be wiped by a "round end" reset that ran on every End Turn, right
// after the TurnStart hooks.
func TestDispatchTurnStart_ArmedStateSurvivesUntilUsed(t *testing.T) {
	setupTestBalance()
	manager := setupTestManager()
	squadID := createTestSquadWithPerks(manager, PerkCounterpunch)
	InitializeRoundState(squadID, manager)
	d := &SquadPerkDispatcher{}

	// Last turn: attacked by an enemy, did not attack.
	enemy := ecs.EntityID(9999)
	d.DispatchAttackResolved(enemy, squadID, manager)

	d.DispatchTurnStart([]ecs.EntityID{squadID}, 2, manager)

	state := GetPerkState[*CounterpunchState](GetRoundState(squadID, manager), PerkCounterpunch)
	if state == nil || !state.Ready {
		t.Fatal("Counterpunch is not armed after the turn start")
	}

	mods := &combattypes.DamageModifiers{DamageMultiplier: 1.0}
	d.AttackerDamageMod(1, 2, squadID, enemy, mods, manager)
	if mods.DamageMultiplier != 1.4 {
		t.Errorf("armed Counterpunch gave %v, want 1.4", mods.DamageMultiplier)
	}

	d.DispatchAttackResolved(squadID, enemy, manager)
	if state.Ready {
		t.Error("Counterpunch still armed after the squad attacked")
	}
}
