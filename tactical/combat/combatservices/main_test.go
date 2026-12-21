package combatservices

import (
	"os"
	"testing"

	"game_main/tactical/combat/combatmath"
	testfx "game_main/testing"
)

// TestMain loads the real combat balance file. Combat reads counterattack and
// critical-hit multipliers straight from it, with no code defaults; without it
// every counterattack and critical hit would be multiplied by zero.
func TestMain(m *testing.M) {
	testfx.UseRealAssets()
	if err := combatmath.LoadCombatBalanceConfig(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
