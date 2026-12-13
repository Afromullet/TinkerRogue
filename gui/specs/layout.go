package specs

// LayoutConfig holds the screen dimensions that panel fractions are resolved against.
type LayoutConfig struct {
	ScreenWidth  int
	ScreenHeight int
}

// NewLayoutConfig creates a layout configuration from screen dimensions
func NewLayoutConfig(screenWidth, screenHeight int) *LayoutConfig {
	return &LayoutConfig{
		ScreenWidth:  screenWidth,
		ScreenHeight: screenHeight,
	}
}

// ========================================
// PANEL WIDTH PERCENTAGES
// ========================================

const (
	// Narrow side panels (stats display, faction info)
	PanelWidthNarrow = 0.15

	// Medium panels (filters, secondary content)
	PanelWidthMedium = 0.3

	// Wide panels (top bars, main content areas)
	PanelWidthWide = 0.4

	// Extra wide panels (detail views, full-width content)
	PanelWidthExtraWide = 0.45
)

// ========================================
// PANEL HEIGHT PERCENTAGES
// ========================================

const (
	// Tiny panels (top bars, button containers)
	PanelHeightTiny = 0.08

	// Small panels (faction info, header sections)
	PanelHeightSmall = 0.12

	// Quarter screen height
	PanelHeightQuarter = 0.25

	// Half screen height
	PanelHeightHalf = 0.5

	// Tall panels (detail views, list containers)
	PanelHeightTall = 0.75
)

// ========================================
// STANDARD PADDING PERCENTAGES
// ========================================

const (
	// Extra small padding (replaces 8-10px hardcoded values)
	PaddingExtraSmall = 0.0125 // ~10px at 800px screen

	// Tight padding for most panels (replaces 15px hardcoded values)
	PaddingTight = 0.015 // ~12px at 800px screen, ~18px at 1200px

	// Standard padding between elements (replaces 20px hardcoded values)
	PaddingStandard = 0.02 // ~16px at 800px, ~24px at 1200px
)

// ========================================
// LAYOUT OFFSET CONSTANTS
// ========================================

const (
	// Space reserved at bottom for button containers
	BottomButtonOffset = 0.08
)

// ========================================
// UI MODE LAYOUT SPECIFICATIONS
// ========================================

// CombatModeLayout defines layout constants for combat mode
const (
	// Panel widths
	CombatTurnOrderWidth   = 0.4  // Top center turn order bar
	CombatFactionInfoWidth = 0.18 // Top left faction info
	CombatSquadDetailWidth = 0.18 // Left side squad detail

	// Panel heights
	CombatTurnOrderHeight   = 0.08 // Top bar (8% from top)
	CombatFactionInfoHeight = 0.10 // Faction info (10% at very top)
	CombatSquadDetailHeight = 0.25 // Squad detail (25% of middle area)
	CombatLogHeight         = 0.15 // Combat log (15% at bottom)

	// Spell selection panel (right side, shown during spell mode)
	CombatSpellPanelWidth   = 0.25
	CombatSpellPanelHeight  = 0.55
	CombatSpellListHeight   = 0.25
	CombatSpellDetailHeight = 0.15

	// Artifact activation panel (right side, shown during artifact mode)
	CombatArtifactPanelWidth   = 0.25
	CombatArtifactPanelHeight  = 0.50
	CombatArtifactListHeight   = 0.20
	CombatArtifactDetailHeight = 0.15

	// Inspect formation panel (right side, shown during inspect mode)
	CombatInspectPanelWidth  = 0.22
	CombatInspectPanelHeight = 0.60

	// Sub-menu offset (vertical gap above bottom buttons)
	CombatSubMenuOffset = 0.15

	// Layer status indicator (top-right overlay)
	CombatLayerStatusWidth  = 0.15
	CombatLayerStatusHeight = 0.08
)

// SquadEditorLayout defines layout constants for squad editor mode
const (
	// Commander selector height (used by artifact mode's squad selector bar)
	CommanderSelectorHeight = 0.06

	// Squad selector list (left, includes commander row and squad operation buttons)
	SquadEditorSquadListWidth  = 0.22
	SquadEditorSquadListHeight = 0.80

	// Unit list panel (right side, shown on demand via SubMenuController)
	SquadEditorUnitPanelWidth  = 0.22
	SquadEditorUnitPanelHeight = 0.60

	// Roster panel (right side, shown on demand via SubMenuController)
	SquadEditorRosterPanelWidth  = 0.22
	SquadEditorRosterPanelHeight = 0.50

	// Perk panel (right side, shown on demand via SubMenuController)
	SquadEditorPerkPanelWidth  = 0.25
	SquadEditorPerkPanelHeight = 0.70

	// Sub-menu offset (vertical gap above bottom buttons)
	SquadEditorSubMenuOffset = 0.15
)

// ProgressionModeLayout defines layout constants for the progression library mode.
const (
	// Library panels (perks on left, spells on right) — locked/unlocked lists + detail + unlock button.
	ProgressionLibraryPanelWidth  = PanelWidthMedium // 0.30
	ProgressionLibraryPanelHeight = 0.70

	// Header panel (center-top) — Arcana / Skill totals and title label.
	ProgressionHeaderWidth  = 0.50
	ProgressionHeaderHeight = CommanderSelectorHeight
)

// UnitPurchaseLayout defines layout constants for unit purchase mode
const (
	// Unit list (left side)
	UnitPurchaseListWidth  = 0.35
	UnitPurchaseListHeight = 0.7

	// Resource display (top-center)
	UnitPurchaseResourceHeight = 0.08
)

// RaidModeLayout defines layout constants for raid mode panels
const (
	// Floor map panel (main raid view)
	RaidFloorMapWidth  = 0.8
	RaidFloorMapHeight = 0.85

	// Deploy panel (pre-encounter squad selection)
	RaidDeployWidth  = 0.7
	RaidDeployHeight = 0.75

	// Summary panel (post-encounter results)
	RaidSummaryWidth  = 0.6
	RaidSummaryHeight = 0.65
)
