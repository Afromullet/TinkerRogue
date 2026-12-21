package battlelog

import (
	"fmt"
	"sort"
	"strings"

	"game_main/tactical/combat/combattypes"

	"github.com/bytearena/ecs"
)

// GenerateEngagementSummary creates per-unit summaries from CombatLog.
// Aggregates AttackEvents by attacker to produce high-level action summaries.
func GenerateEngagementSummary(log *combattypes.CombatLog) *EngagementSummary {
	if log == nil {
		return &EngagementSummary{
			AttackerSummaries: []UnitActionSummary{},
			DefenderSummaries: []UnitActionSummary{},
		}
	}

	// Build name map for heal target lookups
	nameMap := make(map[ecs.EntityID]string)
	for _, u := range log.AttackingUnits {
		nameMap[u.UnitID] = u.UnitName
	}
	for _, u := range log.DefendingUnits {
		nameMap[u.UnitID] = u.UnitName
	}

	// Build attacker summaries
	attackerSummaries := make([]UnitActionSummary, 0, len(log.AttackingUnits))
	for _, unitSnapshot := range log.AttackingUnits {
		summary := buildUnitSummary(unitSnapshot.UnitID, unitSnapshot, log.AttackEvents, nameMap)
		// Add heal data for this unit
		applyHealData(&summary, unitSnapshot.UnitID, log.HealEvents, nameMap)
		attackerSummaries = append(attackerSummaries, summary)
	}

	// Build defender summaries from counterattack events
	defenderSummaries := make([]UnitActionSummary, 0, len(log.DefendingUnits))
	for _, unitSnapshot := range log.DefendingUnits {
		// Filter counterattack events for this defender
		counterEvents := filterCounterattackEventsByAttacker(unitSnapshot.UnitID, log.AttackEvents)

		// Only create summary if this unit counterattacked or healed
		healEvents := filterHealEventsByHealer(unitSnapshot.UnitID, log.HealEvents)
		if len(counterEvents) > 0 || len(healEvents) > 0 {
			summary := buildUnitSummary(unitSnapshot.UnitID, unitSnapshot, counterEvents, nameMap)
			applyHealData(&summary, unitSnapshot.UnitID, log.HealEvents, nameMap)
			defenderSummaries = append(defenderSummaries, summary)
		}
	}

	return &EngagementSummary{
		AttackerSummaries: attackerSummaries,
		DefenderSummaries: defenderSummaries,
	}
}

// buildUnitSummary aggregates AttackEvents for a specific attacker. nameMap supplies
// display names for engagement targets and must include every unit referenced by events.
func buildUnitSummary(unitID ecs.EntityID, unitSnapshot combattypes.UnitSnapshot, events []combattypes.AttackEvent, nameMap map[ecs.EntityID]string) UnitActionSummary {
	// Filter events for this attacker
	unitEvents := filterEventsByAttacker(unitID, events)

	// Initialize summary
	summary := UnitActionSummary{
		UnitID:   unitID,
		UnitName: unitSnapshot.UnitName,
		Role:     unitSnapshot.RoleName,
		GridPos: GridPosition{
			Row: unitSnapshot.GridRow,
			Col: unitSnapshot.GridCol,
		},
		TargetedRows:    []int{},
		TargetedColumns: []int{},
		TargetedCells:   []GridPosition{},
		UnitsEngaged:    []UnitEngagement{},
	}

	// Early return if no events
	if len(unitEvents) == 0 {
		summary.Summary = fmt.Sprintf("%s did not attack", unitSnapshot.UnitName)
		return summary
	}

	// Aggregate targeting data
	summary.TargetedRows = uniqueRows(unitEvents)
	summary.TargetedColumns = uniqueCols(unitEvents)
	summary.TargetedCells = uniqueCells(unitEvents)
	summary.TargetMode = getTargetMode(unitEvents)

	// Build per-target engagement list
	engagementMap := make(map[ecs.EntityID]*UnitEngagement)
	var targetOrder []ecs.EntityID // targets in the order they were first hit
	for _, event := range unitEvents {
		if existing, ok := engagementMap[event.DefenderID]; ok {
			// Update existing engagement (multiple attacks on same target)
			existing.DamageDealt += event.FinalDamage
			if event.WasKilled {
				existing.WasKilled = true
			}
			// Keep highest outcome priority (CRITICAL > HIT > DODGE > MISS)
			if outcomeRank(event.HitResult.Type) > outcomeRank(parseOutcome(existing.Outcome)) {
				existing.Outcome = formatOutcome(event.HitResult.Type)
			}
		} else {
			// New engagement
			targetOrder = append(targetOrder, event.DefenderID)
			engagementMap[event.DefenderID] = &UnitEngagement{
				TargetID:    event.DefenderID,
				TargetName:  getTargetName(event, nameMap),
				Outcome:     formatOutcome(event.HitResult.Type),
				DamageDealt: event.FinalDamage,
				WasKilled:   event.WasKilled,
			}
		}
	}

	// List targets in the order they were first hit, so the same battle always
	// writes the same log (ranging over the map would shuffle them).
	summary.UnitsEngaged = make([]UnitEngagement, 0, len(engagementMap))
	for _, targetID := range targetOrder {
		summary.UnitsEngaged = append(summary.UnitsEngaged, *engagementMap[targetID])
	}

	// Count outcomes
	for _, event := range unitEvents {
		summary.TotalAttacks++
		summary.TotalDamage += event.FinalDamage

		if event.WasKilled {
			summary.UnitsKilled++
		}

		switch event.HitResult.Type {
		case combattypes.HitTypeNormal:
			summary.Hits++
		case combattypes.HitTypeCritical:
			summary.Criticals++
			summary.Hits++ // Criticals also count as hits
		case combattypes.HitTypeCounterattack:
			summary.Hits++ // Counterattacks count as hits
		case combattypes.HitTypeMiss:
			summary.Misses++
		case combattypes.HitTypeDodge:
			summary.Dodges++
		}
	}

	// Generate human-readable summary
	summary.Summary = generateSummaryText(&summary)

	return summary
}

// filterEventsByAttacker returns events where AttackerID matches.
func filterEventsByAttacker(unitID ecs.EntityID, events []combattypes.AttackEvent) []combattypes.AttackEvent {
	filtered := []combattypes.AttackEvent{}
	for _, event := range events {
		if event.AttackerID == unitID {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

// filterCounterattackEventsByAttacker returns counterattack events where AttackerID matches.
// Only returns events with IsCounterattack == true
func filterCounterattackEventsByAttacker(unitID ecs.EntityID, events []combattypes.AttackEvent) []combattypes.AttackEvent {
	filtered := []combattypes.AttackEvent{}
	for _, event := range events {
		if event.AttackerID == unitID && event.IsCounterattack {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

// uniqueInts extracts unique integer values from events using the given extractor.
func uniqueInts(events []combattypes.AttackEvent, extractor func(combattypes.AttackEvent) int) []int {
	seen := make(map[int]bool)
	for _, event := range events {
		seen[extractor(event)] = true
	}

	result := make([]int, 0, len(seen))
	for v := range seen {
		result = append(result, v)
	}
	sort.Ints(result)
	return result
}

func uniqueRows(events []combattypes.AttackEvent) []int {
	return uniqueInts(events, func(e combattypes.AttackEvent) int { return e.TargetInfo.TargetRow })
}

func uniqueCols(events []combattypes.AttackEvent) []int {
	return uniqueInts(events, func(e combattypes.AttackEvent) int { return e.TargetInfo.TargetCol })
}

// uniqueCells extracts unique (row, col) pairs for Magic attacks.
func uniqueCells(events []combattypes.AttackEvent) []GridPosition {
	cellSet := make(map[GridPosition]bool)
	for _, event := range events {
		if event.TargetInfo.TargetMode == "Magic" {
			cell := GridPosition{
				Row: event.TargetInfo.TargetRow,
				Col: event.TargetInfo.TargetCol,
			}
			cellSet[cell] = true
		}
	}

	cells := make([]GridPosition, 0, len(cellSet))
	for cell := range cellSet {
		cells = append(cells, cell)
	}
	sort.Slice(cells, func(i, j int) bool {
		if cells[i].Row != cells[j].Row {
			return cells[i].Row < cells[j].Row
		}
		return cells[i].Col < cells[j].Col
	})
	return cells
}

// getTargetMode returns the target mode of the first attack event. All events
// of one engagement share the attacker's mode, so the first one is representative.
func getTargetMode(events []combattypes.AttackEvent) string {
	if len(events) == 0 {
		return ""
	}
	return events[0].TargetInfo.TargetMode
}

// getTargetName looks up the defender's display name from the per-engagement nameMap.
// Falls back to Unit_<id> only when the target is not in either squad snapshot —
// which should not happen for normal combat but guards against malformed logs.
func getTargetName(event combattypes.AttackEvent, nameMap map[ecs.EntityID]string) string {
	if name, ok := nameMap[event.DefenderID]; ok && name != "" {
		return name
	}
	return fmt.Sprintf("Unit_%d", event.DefenderID)
}

// formatOutcome converts HitType to string.
func formatOutcome(hitType combattypes.HitType) string {
	return hitType.String()
}

// parseOutcome converts string back to HitType for ranking.
func parseOutcome(outcome string) combattypes.HitType {
	switch outcome {
	case "MISS":
		return combattypes.HitTypeMiss
	case "DODGE":
		return combattypes.HitTypeDodge
	case "HIT":
		return combattypes.HitTypeNormal
	case "CRITICAL":
		return combattypes.HitTypeCritical
	case "COUNTERATTACK":
		return combattypes.HitTypeCounterattack
	default:
		return combattypes.HitTypeMiss
	}
}

// outcomeRank returns priority rank for outcome (higher = better).
func outcomeRank(hitType combattypes.HitType) int {
	switch hitType {
	case combattypes.HitTypeCritical:
		return 3
	case combattypes.HitTypeCounterattack:
		return 2
	case combattypes.HitTypeNormal:
		return 2
	case combattypes.HitTypeDodge:
		return 1
	case combattypes.HitTypeMiss:
		return 0
	default:
		return 0
	}
}

// generateSummaryText creates a human-readable summary.
func generateSummaryText(summary *UnitActionSummary) string {
	if summary.TotalAttacks == 0 && summary.TotalHealing == 0 {
		return fmt.Sprintf("%s did not attack", summary.UnitName)
	}
	if summary.TotalAttacks == 0 && summary.TotalHealing > 0 {
		return fmt.Sprintf("%s: healed %d unit(s) for %d total HP", summary.UnitName, summary.UnitsHealed, summary.TotalHealing)
	}

	var parts []string

	// Targeting info
	if len(summary.TargetedRows) > 0 {
		rowsStr := formatIntSlice(summary.TargetedRows)
		parts = append(parts, fmt.Sprintf("attacked rows %s", rowsStr))
	} else if len(summary.TargetedColumns) > 0 {
		colsStr := formatIntSlice(summary.TargetedColumns)
		parts = append(parts, fmt.Sprintf("attacked columns %s", colsStr))
	} else if len(summary.TargetedCells) > 0 {
		parts = append(parts, "attacked specific cells")
	}

	// Per-target details
	targetDetails := []string{}
	for _, eng := range summary.UnitsEngaged {
		detail := ""
		if eng.WasKilled {
			detail = fmt.Sprintf("%s %s for %d (killed)", eng.Outcome, eng.TargetName, eng.DamageDealt)
		} else if eng.DamageDealt > 0 {
			detail = fmt.Sprintf("%s %s for %d", eng.Outcome, eng.TargetName, eng.DamageDealt)
		} else {
			detail = fmt.Sprintf("%s %s", eng.Outcome, eng.TargetName)
		}
		targetDetails = append(targetDetails, detail)
	}

	if len(targetDetails) > 0 {
		parts = append(parts, strings.Join(targetDetails, ", "))
	}

	// Outcome summary
	outcomeParts := []string{}
	if summary.Hits > 0 {
		outcomeParts = append(outcomeParts, fmt.Sprintf("%d hit", summary.Hits))
	}
	if summary.Criticals > 0 {
		outcomeParts = append(outcomeParts, fmt.Sprintf("%d critical", summary.Criticals))
	}
	if summary.Misses > 0 {
		outcomeParts = append(outcomeParts, fmt.Sprintf("%d miss", summary.Misses))
	}
	if summary.Dodges > 0 {
		outcomeParts = append(outcomeParts, fmt.Sprintf("%d dodge", summary.Dodges))
	}

	if len(outcomeParts) > 0 {
		parts = append(parts, strings.Join(outcomeParts, ", "))
	}

	// Total damage
	if summary.TotalDamage > 0 {
		parts = append(parts, fmt.Sprintf("%d total damage", summary.TotalDamage))
	}

	// Healing info
	if summary.TotalHealing > 0 {
		parts = append(parts, fmt.Sprintf("healed %d unit(s) for %d total HP", summary.UnitsHealed, summary.TotalHealing))
	}

	return fmt.Sprintf("%s: %s", summary.UnitName, strings.Join(parts, "; "))
}

// formatIntSlice formats an integer slice as comma-separated string.
func formatIntSlice(nums []int) string {
	strs := make([]string, len(nums))
	for i, n := range nums {
		strs[i] = fmt.Sprintf("%d", n)
	}
	return strings.Join(strs, ",")
}

// filterHealEventsByHealer returns heal events where HealerID matches.
func filterHealEventsByHealer(unitID ecs.EntityID, events []combattypes.HealEvent) []combattypes.HealEvent {
	var filtered []combattypes.HealEvent
	for _, event := range events {
		if event.HealerID == unitID {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

// applyHealData populates heal fields on a UnitActionSummary from HealEvents.
func applyHealData(summary *UnitActionSummary, unitID ecs.EntityID, healEvents []combattypes.HealEvent, nameMap map[ecs.EntityID]string) {
	unitHeals := filterHealEventsByHealer(unitID, healEvents)
	if len(unitHeals) == 0 {
		return
	}

	targetsSeen := make(map[ecs.EntityID]bool)
	healMap := make(map[ecs.EntityID]*HealEngagement)
	var targetOrder []ecs.EntityID // targets in the order they were first healed

	for _, h := range unitHeals {
		summary.TotalHealing += h.HealAmount
		targetsSeen[h.TargetID] = true

		if existing, ok := healMap[h.TargetID]; ok {
			existing.HealAmount += h.HealAmount
		} else {
			targetName := nameMap[h.TargetID]
			if targetName == "" {
				targetName = fmt.Sprintf("Unit_%d", h.TargetID)
			}
			targetOrder = append(targetOrder, h.TargetID)
			healMap[h.TargetID] = &HealEngagement{
				TargetID:   h.TargetID,
				TargetName: targetName,
				HealAmount: h.HealAmount,
			}
		}
	}

	summary.UnitsHealed = len(targetsSeen)
	summary.HealsPerformed = make([]HealEngagement, 0, len(healMap))
	for _, targetID := range targetOrder {
		summary.HealsPerformed = append(summary.HealsPerformed, *healMap[targetID])
	}
}
