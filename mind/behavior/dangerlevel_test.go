package behavior

import (
	"testing"

	"game_main/tactical/combat/combatstate"
)

// TestFactionThreatLevelManager_Reset verifies Reset drops all tracked faction
// state. This is the leak fix for tech-debt item 7: entity IDs are never
// recycled, so without resetting at combat teardown the map would accumulate one
// dead entry per disposed faction for the whole session.
func TestFactionThreatLevelManager_Reset(t *testing.T) {
	manager := createTestCombatManager()
	cache := combatstate.NewCombatQueryCache(manager)
	mgr := NewFactionThreatLevelManager(manager, cache)
	fm := combatstate.NewCombatFactionManager(manager, cache)

	fm.CreateCombatFaction("Player", true)
	mgr.UpdateAllFactions()
	fm.CreateCombatFaction("Enemy", false)
	mgr.UpdateAllFactions()

	if len(mgr.factions) != 2 {
		t.Fatalf("expected 2 tracked factions before reset, got %d", len(mgr.factions))
	}

	mgr.Reset()

	if len(mgr.factions) != 0 {
		t.Errorf("expected no tracked factions after Reset, got %d", len(mgr.factions))
	}

	// The next update rediscovers every faction still in combat (map is still usable).
	enemy2 := fm.CreateCombatFaction("Enemy2", false)
	mgr.UpdateAllFactions()
	if len(mgr.factions) != 3 {
		t.Errorf("expected 3 tracked factions after post-reset update, got %d", len(mgr.factions))
	}

	// A disposed faction is dropped without anyone unregistering it.
	manager.World.DisposeEntities(manager.FindEntityByID(enemy2))
	mgr.UpdateAllFactions()
	if len(mgr.factions) != 2 {
		t.Errorf("expected 2 tracked factions after one was disposed, got %d", len(mgr.factions))
	}
	if _, tracked := mgr.factions[enemy2]; tracked {
		t.Error("disposed faction is still tracked")
	}
}
