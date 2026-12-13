package guisquads

import (
	"fmt"
	"game_main/gui/framework"
	"game_main/tactical/squads/squadcommands"
	"game_main/tactical/squads/squadservices"
	"game_main/tactical/squads/unitdefs"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
)

// UnitPurchaseMode allows players to buy units and add them to their roster
type UnitPurchaseMode struct {
	framework.BaseMode // Embed common mode infrastructure

	purchaseService *squadservices.UnitPurchaseService

	// Interactive widget references (stored here for refresh/access)
	// These are populated from panel registry after BuildPanels()
	unitList        *widget.List
	detailTextArea  *widget.TextArea
	statsTextArea   *widget.TextArea
	goldLabel       *widget.Text
	rosterLabel     *widget.Text
	buyButton       *widget.Button
	viewStatsButton *widget.Button

	selectedTemplate *unitdefs.UnitTemplate

	// Input action map
	actionMap *framework.ActionMap
}

func NewUnitPurchaseMode(modeManager *framework.UIModeManager) *UnitPurchaseMode {
	mode := &UnitPurchaseMode{}
	mode.SetModeName("unit_purchase")
	mode.SetReturnMode("squad_editor") // ESC returns to squad management
	mode.ModeManager = modeManager
	mode.SetSelf(mode) // Required for panel registry building
	return mode
}

// GetActionMap implements framework.ActionMapProvider.
func (upm *UnitPurchaseMode) GetActionMap() *framework.ActionMap {
	return upm.actionMap
}

func (upm *UnitPurchaseMode) Initialize(ctx *framework.UIContext) error {
	// Create purchase service first (needed by UI builders)
	upm.purchaseService = squadservices.NewUnitPurchaseService(ctx.ECSManager)

	// Build base UI using ModeBuilder (minimal config - panels handled by registry)
	err := framework.NewModeBuilder(&upm.BaseMode, framework.ModeConfig{
		ModeName:   "unit_purchase",
		ReturnMode: "squad_editor",
	}).Build(ctx)

	if err != nil {
		return err
	}

	// Initialize action map for semantic keybindings
	upm.actionMap = framework.DefaultUnitPurchaseBindings()

	// Build panels from registry
	if err := upm.BuildPanels(
		UnitPurchasePanelResourceDisplay,
		UnitPurchasePanelUnitList,
		UnitPurchasePanelDetailPanel,
		UnitPurchasePanelActionButtons,
	); err != nil {
		return err
	}

	// Initialize widget references from registry
	upm.initializeWidgetReferences()

	return nil
}

// initializeWidgetReferences populates mode fields from panel registry
func (upm *UnitPurchaseMode) initializeWidgetReferences() {
	// Resource display
	upm.goldLabel = framework.GetPanelWidget[*widget.Text](upm.Panels, UnitPurchasePanelResourceDisplay, "goldLabel")
	upm.rosterLabel = framework.GetPanelWidget[*widget.Text](upm.Panels, UnitPurchasePanelResourceDisplay, "rosterLabel")

	// Unit list
	upm.unitList = framework.GetPanelWidget[*widget.List](upm.Panels, UnitPurchasePanelUnitList, "unitList")

	// Detail panel
	upm.detailTextArea = framework.GetPanelWidget[*widget.TextArea](upm.Panels, UnitPurchasePanelDetailPanel, "detailTextArea")
	upm.statsTextArea = framework.GetPanelWidget[*widget.TextArea](upm.Panels, UnitPurchasePanelDetailPanel, "statsTextArea")
	upm.viewStatsButton = framework.GetPanelWidget[*widget.Button](upm.Panels, UnitPurchasePanelDetailPanel, "viewStatsButton")

	// Buy button
	upm.buyButton = framework.GetPanelWidget[*widget.Button](upm.Panels, UnitPurchasePanelActionButtons, "buyButton")
}

func (upm *UnitPurchaseMode) updateDetailPanel() {
	if upm.selectedTemplate == nil {
		upm.detailTextArea.SetText("Select a unit to view details")
		upm.viewStatsButton.GetWidget().Disabled = true
		upm.buyButton.GetWidget().Disabled = true
		return
	}

	// Use service to get cost
	cost := upm.purchaseService.GetUnitCost(*upm.selectedTemplate)
	info := fmt.Sprintf("Unit: %s\nCost: %d Gold\n\nRole: %s\nSize: %dx%d",
		upm.selectedTemplate.UnitType,
		cost,
		upm.selectedTemplate.Role.String(),
		upm.selectedTemplate.GridWidth,
		upm.selectedTemplate.GridHeight)

	upm.detailTextArea.SetText(info)

	// Enable buttons
	upm.viewStatsButton.GetWidget().Disabled = false

	// Use service to validate if player can purchase
	validation := upm.purchaseService.CanPurchaseUnit(
		upm.Context.PlayerData.PlayerEntityID,
		*upm.selectedTemplate,
	)
	upm.buyButton.GetWidget().Disabled = !validation.CanPurchase

	// Hide stats when selection changes
	upm.statsTextArea.GetWidget().Visibility = widget.Visibility_Hide
}

func (upm *UnitPurchaseMode) showStats() {
	if upm.selectedTemplate == nil {
		return
	}

	attr := upm.selectedTemplate.Attributes
	stats := fmt.Sprintf("=== STATS ===\n"+
		"HP: %d\n"+
		"Strength: %d\n"+
		"Dexterity: %d\n"+
		"Magic: %d\n"+
		"Leadership: %d\n"+
		"Armor: %d\n"+
		"Weapon: %d\n\n"+
		"=== COMBAT ===\n"+
		"Attack Range: %d\n"+
		"Movement Speed: %d\n"+
		"Target Cells: %d\n"+
		"Cover Value: %.2f\n"+
		"Cover Range: %d",
		attr.GetMaxHealth(),
		attr.Strength,
		attr.Dexterity,
		attr.Magic,
		attr.Leadership,
		attr.Armor,
		attr.Weapon,
		upm.selectedTemplate.AttackRange,
		upm.selectedTemplate.MovementSpeed,
		len(upm.selectedTemplate.TargetCells),
		upm.selectedTemplate.CoverValue,
		upm.selectedTemplate.CoverRange)

	upm.statsTextArea.SetText(stats)
	upm.statsTextArea.GetWidget().Visibility = widget.Visibility_Show
}

func (upm *UnitPurchaseMode) purchaseUnit() {
	if upm.selectedTemplate == nil {
		return
	}

	playerID := upm.Context.PlayerData.PlayerEntityID

	// Create and execute purchase command
	cmd := squadcommands.NewPurchaseUnitCommand(
		upm.Queries.ECSManager,
		upm.purchaseService,
		playerID,
		*upm.selectedTemplate,
	)

	upm.runCommand(cmd)
}

func (upm *UnitPurchaseMode) refreshUnitList() {
	// Repopulate unit list to update owned/available counts
	entries := make([]interface{}, 0, len(unitdefs.Units))
	for i := range unitdefs.Units {
		entries = append(entries, &unitdefs.Units[i])
	}
	upm.unitList.SetEntries(entries)
}

func (upm *UnitPurchaseMode) refreshResourceDisplay() {
	playerID := upm.Context.PlayerData.PlayerEntityID

	// Use service to get player purchase info
	info := upm.purchaseService.GetPlayerPurchaseInfo(playerID)

	upm.goldLabel.Label = fmt.Sprintf("Gold: %d", info.Gold)
	upm.rosterLabel.Label = fmt.Sprintf("Roster: %d/%d", info.RosterCount, info.RosterCapacity)
}

// runCommand validates and executes a purchase command, reports the result in
// the status line and refreshes the panels on success.
func (upm *UnitPurchaseMode) runCommand(cmd squadcommands.SquadCommand) {
	result := squadcommands.Run(cmd)
	if !result.Success {
		upm.SetStatus(fmt.Sprintf("✗ %s", result.Error))
		return
	}
	upm.SetStatus(fmt.Sprintf("✓ %s", result.Description))
	upm.refreshAfterCommand()
}

// refreshAfterCommand refreshes the list, resources and detail panel.
func (upm *UnitPurchaseMode) refreshAfterCommand() {
	upm.refreshUnitList()
	upm.refreshResourceDisplay()
	upm.updateDetailPanel()
}

func (upm *UnitPurchaseMode) Enter(fromMode framework.UIMode) error {
	upm.refreshUnitList()

	// Refresh resource display
	upm.refreshResourceDisplay()

	// Clear selection
	upm.selectedTemplate = nil
	upm.updateDetailPanel()

	return nil
}

func (upm *UnitPurchaseMode) Exit(toMode framework.UIMode) error {
	return nil
}

func (upm *UnitPurchaseMode) Update(deltaTime float64) error {
	return nil
}

func (upm *UnitPurchaseMode) Render(screen *ebiten.Image) {
	// No custom rendering
}

func (upm *UnitPurchaseMode) HandleInput(inputState *framework.InputState) bool {
	// Common input only (ESC key, registered hotkeys)
	return upm.HandleCommonInput(inputState)
}
