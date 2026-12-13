package guiraid

import (
	"fmt"

	"game_main/campaign/raid"
	"game_main/gui/framework"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
)

// RaidMode implements framework.UIMode for the garrison raid interface.
// Coordinates floor map, deployment, and summary sub-panels.
type RaidMode struct {
	framework.BaseMode

	state      *RaidUIState
	raidRunner *raid.RaidRunner

	// Sub-panel controllers
	floorPanel   *FloorMapPanel
	deployPanel  *DeployPanel
	summaryPanel *SummaryPanel

	// Action maps for each sub-panel state
	floorMapActionMap *framework.ActionMap
	deployActionMap   *framework.ActionMap
	summaryActionMap  *framework.ActionMap
}

// NewRaidMode creates a new raid mode.
func NewRaidMode(modeManager *framework.UIModeManager) *RaidMode {
	rm := &RaidMode{
		state: NewRaidUIState(),
	}
	rm.SetModeName("raid")
	rm.SetReturnMode("exploration")
	rm.SetSelf(rm)
	rm.ModeManager = modeManager
	return rm
}

// SetRaidRunner injects the raid runner after construction.
func (rm *RaidMode) SetRaidRunner(runner *raid.RaidRunner) {
	rm.raidRunner = runner
}

// GetActionMap implements framework.ActionMapProvider.
// Returns the action map for the currently active sub-panel.
func (rm *RaidMode) GetActionMap() *framework.ActionMap {
	switch rm.state.CurrentPanel {
	case PanelFloorMap:
		return rm.floorMapActionMap
	case PanelDeploy:
		return rm.deployActionMap
	case PanelSummary:
		return rm.summaryActionMap
	default:
		return nil
	}
}

// Initialize sets up the raid mode's UI infrastructure.
func (rm *RaidMode) Initialize(ctx *framework.UIContext) error {
	err := framework.NewModeBuilder(&rm.BaseMode, framework.ModeConfig{
		ModeName:    "raid",
		ReturnMode:  "exploration",
		StatusLabel: true,
	}).Build(ctx)
	if err != nil {
		return err
	}

	// Initialize action maps for each sub-panel
	rm.floorMapActionMap = framework.DefaultRaidFloorMapBindings()
	rm.deployActionMap = framework.DefaultRaidDeployBindings()
	rm.summaryActionMap = framework.DefaultRaidSummaryBindings()

	// Build panels from registry
	if err := rm.BuildPanels(
		RaidPanelFloorMap,
		RaidPanelDeploy,
		RaidPanelSummary,
	); err != nil {
		return err
	}

	// Initialize sub-panel controllers
	rm.floorPanel = NewFloorMapPanel(rm)
	rm.deployPanel = NewDeployPanel(rm)
	rm.summaryPanel = NewSummaryPanel(rm)

	return nil
}

// Enter is called when switching to raid mode.
func (rm *RaidMode) Enter(fromMode framework.UIMode) error {
	if rm.raidRunner == nil {
		rm.showPanel(PanelFloorMap)
		rm.updateFloorMapDisplay()
		return nil
	}

	// Returning from combat: show the encounter summary. Keyed on the pending result,
	// not on the previous screen, because a battle can end on the attack animation
	// screen as well as on the combat screen.
	if rm.raidRunner.LastEncounterResult != nil {
		rm.OnCombatComplete(rm.raidRunner.LastEncounterResult)
		rm.raidRunner.LastEncounterResult = nil
		return nil
	}

	// Come back to a raid the player retreated from, or start one if none exists
	// (entering this screen is the debug entry point for raids).
	var err error
	if rm.raidRunner.IsActive() {
		err = rm.raidRunner.Resume()
	} else {
		err = rm.raidRunner.StartDefaultRaid(rm.Context.PlayerData.PlayerEntityID)
	}

	rm.showPanel(PanelFloorMap)
	rm.updateFloorMapDisplay()
	if err != nil {
		rm.SetStatus(fmt.Sprintf("Failed to start raid: %v", err))
	}
	return nil
}

// Update is called every frame.
func (rm *RaidMode) Update(deltaTime float64) error {
	if rm.state.CurrentPanel == PanelFloorMap && rm.floorPanel != nil {
		rm.floorPanel.Update(deltaTime)
	}
	return nil
}

// HandleInput processes raid-specific input.
func (rm *RaidMode) HandleInput(inputState *framework.InputState) bool {
	if rm.HandleCommonInput(inputState) {
		return true
	}

	switch rm.state.CurrentPanel {
	case PanelFloorMap:
		return rm.floorPanel.HandleInput(inputState)
	case PanelDeploy:
		return rm.deployPanel.HandleInput(inputState)
	case PanelSummary:
		return rm.summaryPanel.HandleInput(inputState)
	}

	return false
}

// RenderOverlay draws floor map cards on top of the ebitenui panel background.
func (rm *RaidMode) RenderOverlay(screen *ebiten.Image) {
	switch rm.state.CurrentPanel {
	case PanelFloorMap:
		rm.floorPanel.Render(screen)
	case PanelDeploy:
	case PanelSummary:
	}
}

// showPanel switches the active sub-panel.
func (rm *RaidMode) showPanel(panel RaidPanel) {
	rm.state.CurrentPanel = panel

	// Toggle panel visibility
	floorContainer := rm.GetPanelContainer(RaidPanelFloorMap)
	deployContainer := rm.GetPanelContainer(RaidPanelDeploy)
	summaryContainer := rm.GetPanelContainer(RaidPanelSummary)

	if floorContainer != nil {
		floorContainer.GetWidget().Visibility = visibilityFor(panel == PanelFloorMap)
	}
	if deployContainer != nil {
		deployContainer.GetWidget().Visibility = visibilityFor(panel == PanelDeploy)
	}
	if summaryContainer != nil {
		summaryContainer.GetWidget().Visibility = visibilityFor(panel == PanelSummary)
	}
}

func visibilityFor(visible bool) widget.Visibility {
	if visible {
		return widget.Visibility_Show
	}
	return widget.Visibility_Hide_Blocking
}

// updateFloorMapDisplay refreshes the floor map panel content.
func (rm *RaidMode) updateFloorMapDisplay() {
	if rm.floorPanel == nil {
		return
	}

	raidState := raid.GetRaidState(rm.Context.ECSManager)
	if raidState == nil {
		rm.SetStatus("No active raid")
		return
	}

	rm.floorPanel.Refresh(raidState)
	rm.SetStatus(fmt.Sprintf("Floor %d/%d", raidState.CurrentFloor, raidState.TotalFloors))
}

// OnRoomSelected handles room selection from the floor map panel. The runner
// validates the choice and resolves non-combat rooms; this only shows the result.
func (rm *RaidMode) OnRoomSelected(nodeID int) {
	if rm.raidRunner == nil {
		return
	}

	outcome, err := rm.raidRunner.SelectRoom(nodeID)
	if err != nil {
		rm.SetStatus(fmt.Sprintf("Error: %v", err))
		return
	}
	rm.state.SelectedRoomID = nodeID

	switch outcome {
	case raid.RoomNeedsDeployment:
		raidState := raid.GetRaidState(rm.Context.ECSManager)
		if raidState == nil {
			return
		}
		room := raid.GetRoomData(rm.Context.ECSManager, nodeID, raidState.CurrentFloor)
		if room == nil {
			return
		}
		rm.showPanel(PanelDeploy)
		rm.deployPanel.Refresh(raidState, room)

	case raid.RoomRested:
		rm.updateFloorMapDisplay()
		rm.SetStatus("Squads rested")

	case raid.RoomFloorAdvanced:
		rm.updateFloorMapDisplay()
		if raidState := raid.GetRaidState(rm.Context.ECSManager); raidState != nil {
			rm.SetStatus(fmt.Sprintf("Advanced to floor %d/%d", raidState.CurrentFloor, raidState.TotalFloors))
		}

	case raid.RoomRaidWon:
		rm.showPanel(PanelSummary)
		rm.summaryPanel.ShowRaidWon()
	}
}

// OnDeployConfirmed starts the encounter after squad deployment is confirmed.
func (rm *RaidMode) OnDeployConfirmed() {
	if rm.raidRunner == nil {
		return
	}

	if err := rm.raidRunner.StartRoomEncounter(rm.state.SelectedRoomID); err != nil {
		rm.SetStatus(fmt.Sprintf("Error: %v", err))
		rm.showPanel(PanelFloorMap)
		return
	}

	// Combat mode transition is handled by StartRoomEncounter → ExecuteCombatStart
}

// OnCombatComplete is called when combat ends and we return to raid mode.
func (rm *RaidMode) OnCombatComplete(result *raid.RaidEncounterResult) {
	rm.showPanel(PanelSummary)
	rm.summaryPanel.Refresh(result)
}

// OnSummaryDismissed returns to the floor map after viewing the summary, or to
// exploration if the raid is over (won or lost): ending a raid disposes its rooms
// and floors, so there is no floor map left to go back to.
func (rm *RaidMode) OnSummaryDismissed() {
	if rm.raidRunner != nil && !rm.raidRunner.IsActive() {
		rm.ModeManager.SetMode("exploration")
		return
	}

	rm.showPanel(PanelFloorMap)
	rm.updateFloorMapDisplay()
}

// Exit clears transient UI state when leaving raid mode.
func (rm *RaidMode) Exit(toMode framework.UIMode) error {
	rm.state.SelectedRoomID = 0
	return nil
}
