package squadcore

import (
	"game_main/tactical/squads/unitdefs"
)

// SquadLayout places units on the 3x3 squad grid one at a time, finding each a
// free spot its whole footprint fits in. It is how generated squads (encounters,
// garrisons, starting squads) get their formations: a unit that Add accepts is
// guaranteed to be inside the grid and not overlapping anything, so a squad built
// from Units() keeps every unit that was added.
//
// Row 0 is the front. A unit is tried in the rows that suit it first: tanks and
// other melee units toward the front, ranged, magic and support toward the back.
type SquadLayout struct {
	occupied [SquadGridSize][SquadGridSize]bool
	units    []UnitPlacement
}

// NewSquadLayout returns an empty layout.
func NewSquadLayout() *SquadLayout {
	return &SquadLayout{}
}

// Add places a unit in the first free spot that fits it, trying its preferred
// rows first. Returns false, changing nothing, if there is no room.
func (l *SquadLayout) Add(template unitdefs.UnitTemplate) bool {
	width, height := template.Footprint()
	for _, row := range preferredRows(template) {
		for col := 0; col+width <= SquadGridSize; col++ {
			if row+height > SquadGridSize || !l.free(row, col, width, height) {
				continue
			}
			for r := row; r < row+height; r++ {
				for c := col; c < col+width; c++ {
					l.occupied[r][c] = true
				}
			}
			l.units = append(l.units, UnitPlacement{Template: template, Row: row, Col: col})
			return true
		}
	}
	return false
}

func (l *SquadLayout) free(row, col, width, height int) bool {
	for r := row; r < row+height; r++ {
		for c := col; c < col+width; c++ {
			if l.occupied[r][c] {
				return false
			}
		}
	}
	return true
}

// Len returns the number of units placed so far.
func (l *SquadLayout) Len() int {
	return len(l.units)
}

// SetLeader makes the unit at index the squad's leader and gives it the stated
// Leadership (which sets the squad's capacity). Any previous leader is unmarked.
func (l *SquadLayout) SetLeader(index, leadership int) {
	if index < 0 || index >= len(l.units) {
		return
	}
	for i := range l.units {
		l.units[i].IsLeader = false
	}
	l.units[index].IsLeader = true
	l.units[index].Template.Attributes.Leadership = leadership
}

// Units returns the placements, in the order the units were added.
func (l *SquadLayout) Units() []UnitPlacement {
	return append([]UnitPlacement(nil), l.units...)
}

// preferredRows returns the grid rows to try for a unit, best first.
func preferredRows(template unitdefs.UnitTemplate) []int {
	backline := template.Role == unitdefs.RoleSupport ||
		template.AttackType == unitdefs.AttackTypeRanged ||
		template.AttackType == unitdefs.AttackTypeMagic ||
		template.AttackType == unitdefs.AttackTypeHeal
	switch {
	case template.Role == unitdefs.RoleTank:
		return []int{0, 1, 2}
	case backline:
		return []int{2, 1, 0}
	default:
		return []int{1, 0, 2}
	}
}
