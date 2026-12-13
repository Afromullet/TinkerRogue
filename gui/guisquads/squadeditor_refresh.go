package guisquads

import (
	"fmt"

	"game_main/gui/builders"
	"game_main/gui/specs"
	rstr "game_main/tactical/squads/roster"
	"game_main/tactical/squads/squadcommands"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
	"github.com/ebitenui/ebitenui/widget"
)

// UI refresh logic for SquadEditorMode

// replaceListInContainer removes an old list widget from a container, creates a new one,
// and re-inserts it after the title label while preserving any trailing children (buttons, etc).
func (sem *SquadEditorMode) replaceListInContainer(
	container *widget.Container,
	oldWidget *widget.List,
	createNew func() *widget.List,
) *widget.List {
	if container == nil {
		return oldWidget
	}
	container.RemoveChild(oldWidget)
	newWidget := createNew()
	children := container.Children()
	container.RemoveChildren()
	container.AddChild(children[0]) // Title label
	container.AddChild(newWidget)
	for i := 1; i < len(children); i++ {
		container.AddChild(children[i])
	}
	return newWidget
}

// refreshCurrentSquad loads the current squad's data into the UI
func (sem *SquadEditorMode) refreshCurrentSquad() {
	if !sem.squadNav.HasSquads() {
		return
	}

	currentSquadID := sem.squadNav.CurrentID()

	// Load squad formation into grid
	sem.loadSquadFormation(currentSquadID)

	// Refresh unit list
	sem.rebuildUnitListWidget(currentSquadID)

	// Refresh perk panel if visible
	if sem.perkPanel != nil && sem.subMenus.IsActive("perks") {
		sem.perkPanel.refreshPerkPanel()
	}

	// Update status
	squadName := squadcore.GetSquadName(currentSquadID, sem.Queries.ECSManager)
	sem.SetStatus(fmt.Sprintf("Editing squad: %s", squadName))
}

// refreshSquadSelector updates the squad selector list (rebuilds widget)
func (sem *SquadEditorMode) refreshSquadSelector() {
	container := sem.GetPanelContainer(SquadEditorPanelSquadSelector)
	sem.squadSelector = sem.replaceListInContainer(container, sem.squadSelector, func() *widget.List {
		return CreateSquadList(SquadListConfig{
			SquadIDs:      sem.squadNav.AllIDs,
			Manager:       sem.Context.ECSManager,
			ScreenWidth:   sem.Layout.ScreenWidth,
			ScreenHeight:  sem.Layout.ScreenHeight,
			WidthPercent:  0.2,
			HeightPercent: 0.4,
			OnSelect: func(squadID ecs.EntityID) {
				sem.onSquadSelected(squadID)
			},
		})
	})
}

// rebuildUnitListWidget updates the unit list for the current squad (rebuilds widget)
func (sem *SquadEditorMode) rebuildUnitListWidget(squadID ecs.EntityID) {
	unitIDs := squadcore.GetUnitIDsInSquad(squadID, sem.Queries.ECSManager)

	panelWidth := int(float64(sem.Layout.ScreenWidth) * specs.SquadEditorUnitPanelWidth)
	panelHeight := int(float64(sem.Layout.ScreenHeight) * specs.SquadEditorUnitPanelHeight)

	sem.unitList = sem.replaceListInContainer(sem.unitContent, sem.unitList, func() *widget.List {
		return CreateUnitList(UnitListConfig{
			UnitIDs:       unitIDs,
			Manager:       sem.Queries.ECSManager,
			ScreenWidth:   panelWidth,
			ScreenHeight:  panelHeight,
			WidthPercent:  1.0,
			HeightPercent: 0.50,
		})
	})
}

// refreshRosterList updates the available units from player's roster (rebuilds widget)
func (sem *SquadEditorMode) refreshRosterList() {
	roster := rstr.GetPlayerRoster(sem.Context.PlayerData.PlayerEntityID, sem.Queries.ECSManager)
	if roster == nil {
		return
	}

	unitDetails := roster.GetAvailableUnitDetails(sem.Queries.ECSManager)

	entries := make([]interface{}, len(unitDetails))
	for i, detail := range unitDetails {
		entries[i] = detail
	}

	if len(entries) == 0 {
		entries = []interface{}{rstr.RosterUnitEntry{Name: "No units available"}}
	}

	sem.rosterList = sem.replaceListInContainer(sem.rosterContent, sem.rosterList, func() *widget.List {
		return builders.CreateListWithConfig(builders.ListConfig{
			Entries:   entries,
			MinWidth:  400,
			MinHeight: 200,
			EntryLabelFunc: func(e interface{}) string {
				entry := e.(rstr.RosterUnitEntry)
				if entry.TemplateName == "" {
					return entry.Name
				}
				return fmt.Sprintf("%s (%s)", entry.Name, entry.TemplateName)
			},
		})
	})
}

// refreshAllUI syncs squad data and refreshes all UI elements.
// If resetIndex is true, the squad index is reset to 0.
// Otherwise, the index is clamped to valid range.
func (sem *SquadEditorMode) refreshAllUI(resetIndex bool) {
	sem.squadNav.Load(sem.Context.GetSquadRosterOwnerID(), sem.Context.ECSManager)

	if resetIndex {
		sem.squadNav.ResetIndex()
	}

	sem.refreshSquadSelector()
	if sem.squadNav.HasSquads() {
		sem.refreshCurrentSquad()
	}
	sem.refreshRosterList()
}

// runCommand validates and executes a squad command, reports the result in the
// status line and refreshes the UI on success.
func (sem *SquadEditorMode) runCommand(cmd squadcommands.SquadCommand) {
	result := squadcommands.Run(cmd)
	if !result.Success {
		sem.SetStatus(fmt.Sprintf("✗ %s", result.Error))
		return
	}
	sem.SetStatus(fmt.Sprintf("✓ %s", result.Description))
	sem.refreshAfterCommand()
}

// refreshAfterCommand is called after successful command execution to update the UI
func (sem *SquadEditorMode) refreshAfterCommand() {
	sem.refreshAllUI(false)
}
