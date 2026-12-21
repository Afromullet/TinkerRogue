package core

import (
	"strings"

	"game_main/campaign/overworld/ids"
)

// NodeCategory represents the type of overworld node
type NodeCategory string

const (
	NodeCategoryThreat     NodeCategory = "threat"
	NodeCategorySettlement NodeCategory = "settlement"
	NodeCategoryFortress   NodeCategory = "fortress"
)

// ThreatType represents different categories of threats.
// Now string-based for flexibility - can add new types via JSON without code changes.
type ThreatType string

// Threat type constants (optional - for IDE autocomplete and type safety)
// The actual types are defined in nodeDefinitions.json
const (
	ThreatNecromancer ThreatType = "necromancer"
	ThreatBanditCamp  ThreatType = "banditcamp"
	ThreatCorruption  ThreatType = "corruption"
)

// String returns human-readable threat name.
// Uses NodeRegistry for data-driven lookup.
func (t ThreatType) String() string {
	return GetNodeRegistry().GetDisplayName(t)
}

// EncounterTypeID returns the JSON encounter type ID for this threat.
// Uses NodeRegistry for data-driven lookup.
// These IDs match the "encounter.typeId" field in assets/gamedata/encounterdata.json.
func (t ThreatType) EncounterTypeID() ids.EncounterTypeID {
	return GetNodeRegistry().GetEncounterTypeID(t)
}

// AsNodeTypeID returns the threat type encoded as a NodeTypeID for registry lookups.
func (t ThreatType) AsNodeTypeID() ids.NodeTypeID {
	return ids.NodeTypeID(t)
}

// FactionType represents different faction types
type FactionType int

const (
	FactionNecromancers FactionType = iota // Undead necromancer faction
	FactionBandits                         // Bandit faction
	FactionBeasts                          // Beast faction
	FactionOrcs                            // Orc faction
	FactionCultists                        // Corruption/cultist faction

)

// AllFactionTypes lists every faction type.
var AllFactionTypes = []FactionType{
	FactionNecromancers, FactionBandits, FactionBeasts, FactionOrcs, FactionCultists,
}

// ParseFactionType converts a faction type name from game data ("orcs", "Orcs")
// to a FactionType. The names are the String() names, compared without case, so
// the list of faction types exists once.
func ParseFactionType(name string) (FactionType, bool) {
	for _, f := range AllFactionTypes {
		if strings.EqualFold(f.String(), name) {
			return f, true
		}
	}
	return 0, false
}

// FactionIntent represents current strategic objective
type FactionIntent int

const (
	IntentExpand  FactionIntent = iota // Claim new territory
	IntentFortify                      // Increase strength, spawn threats
	IntentRaid                         // Attack player or rival faction
	IntentRetreat                      // Abandon weak positions
	IntentIdle                         // No action (weak factions)
)

// String returns human-readable faction type name
func (f FactionType) String() string {
	switch f {
	case FactionNecromancers:
		return "Necromancers"
	case FactionBandits:
		return "Bandits"
	case FactionOrcs:
		return "Orcs"
	case FactionBeasts:
		return "Beasts"
	case FactionCultists:
		return "Cultists"
	default:
		return "Unknown"
	}
}

// --- Owner / Faction Helpers ---

// OwnerIDFromFaction returns the canonical OwnerID string for a faction type.
func OwnerIDFromFaction(f FactionType) ids.OwnerID {
	return ids.OwnerID(f.String())
}

// FactionIDFor returns the canonical FactionID string for a faction type.
func FactionIDFor(f FactionType) ids.FactionID {
	return ids.FactionID(f.String())
}

// VictoryCondition represents win/loss state
type VictoryCondition int

const (
	VictoryNone        VictoryCondition = iota // Game in progress
	VictoryPlayerWins                          // Player eliminated all threats
	VictoryPlayerLoses                         // Player overwhelmed
)

// VictoryStateData records the outcome of the overworld game. Written only by
// victory.CheckVictoryCondition.
type VictoryStateData struct {
	Condition   VictoryCondition // VictoryNone while the game is in progress
	Reason      string           // Message for the player once the game is decided
	ThreatsSeen bool             // A threat has existed; the game cannot be won before one has
}

// EventType categorizes overworld events
type EventType int

const (
	EventThreatSpawned        EventType = iota // New threat appeared
	EventThreatEvolved                         // Threat gained intensity
	EventThreatDestroyed                       // Threat eliminated
	EventFactionExpanded                       // Faction claimed territory
	EventFactionRaid                           // Faction launched raid
	EventVictory                               // Player won
	EventDefeat                                // Player lost
	EventCombatResolved                        // Combat outcome applied
	EventPlayerNodePlaced                      // Player placed a node
	EventInfluenceSynergy                      // Synergy cluster formed
	EventInfluenceCompetition                  // Faction rivalry detected
	EventInfluenceSuppression                  // Player node suppressing threat
	EventGarrisonAssigned                      // Squad assigned to garrison
	EventGarrisonRemoved                       // Squad removed from garrison
	EventGarrisonAttacked                      // Enemy faction attacking a garrisoned node
	EventGarrisonDefended                      // Garrison successfully defended
	EventNodeCaptured                          // Node ownership changed after garrison defeat
)

func (e EventType) String() string {
	switch e {
	case EventThreatSpawned:
		return "Threat Spawned"
	case EventThreatEvolved:
		return "Threat Evolved"
	case EventThreatDestroyed:
		return "Threat Destroyed"
	case EventFactionExpanded:
		return "Faction Expanded"
	case EventFactionRaid:
		return "Faction Raid"
	case EventVictory:
		return "Victory"
	case EventDefeat:
		return "Defeat"
	case EventCombatResolved:
		return "Combat Resolved"
	case EventPlayerNodePlaced:
		return "Player Node Placed"
	case EventInfluenceSynergy:
		return "Influence Synergy"
	case EventInfluenceCompetition:
		return "Influence Competition"
	case EventInfluenceSuppression:
		return "Influence Suppression"
	case EventGarrisonAssigned:
		return "Garrison Assigned"
	case EventGarrisonRemoved:
		return "Garrison Removed"
	case EventGarrisonAttacked:
		return "Garrison Attacked"
	case EventGarrisonDefended:
		return "Garrison Defended"
	case EventNodeCaptured:
		return "Node Captured"
	default:
		return "Unknown Event"
	}
}
