package framework

// ModeName identifies a UI mode. Every mode has exactly one constant here; use
// the constant wherever a mode is named (registration, transitions, return
// modes, comparisons) so that a misspelled name does not compile.
type ModeName string

const (
	// Tactical context
	ModeExploration     ModeName = "exploration"
	ModeCombat          ModeName = "combat"
	ModeCombatAnimation ModeName = "combat_animation"
	ModeRaid            ModeName = "raid"

	// Overworld context
	ModeOverworld     ModeName = "overworld"
	ModeNodePlacement ModeName = "node_placement"

	// Squad management. Registered in the overworld context when there is an
	// overworld, and in the tactical context in roguelike mode.
	ModeSquadEditor     ModeName = "squad_editor"
	ModeUnitPurchase    ModeName = "unit_purchase"
	ModeUnitView        ModeName = "unit_view"
	ModeArtifactManager ModeName = "artifact_manager"
	ModeProgression     ModeName = "progression_manager"
)
