package combatstate

import (
	"game_main/core/common"
	"game_main/tactical/squads/squadcore"

	"github.com/bytearena/ecs"
)

// Component and tag variables
var (
	CombatFactionComponent     *ecs.Component
	TurnStateComponent         *ecs.Component
	ActionStateComponent       *ecs.Component
	FactionMembershipComponent *ecs.Component

	FactionTag   ecs.Tag
	TurnStateTag ecs.Tag
)

// Package-level Views for zero-allocation queries.
// Initialized in init(); automatically maintained by the ECS library.
var (
	factionView     *ecs.View
	combatSquadView *ecs.View // View on squads.SquadTag, used by GetSquadsForFaction
)

type FactionData struct {
	FactionID          ecs.EntityID // Unique faction identifier
	Name               string       // Display name (e.g., "Player", "Goblins")
	Mana               int          // Current mana for magic abilities
	MaxMana            int          // Maximum mana capacity
	IsPlayerControlled bool         // True if controlled by player
	PlayerID           int          // Player identifier (0 = AI, 1 = Player 1, 2 = Player 2, etc.)
	PlayerName         string       // Display name for player ("Player 1", "Player 2", or custom)
	EncounterID        ecs.EntityID // Encounter this faction belongs to (0 if not from encounter)
}

type TurnStateData struct {
	CurrentRound     int            // Current round number (starts at 1)
	TurnOrder        []ecs.EntityID // Faction IDs in order (randomized at start)
	CurrentTurnIndex int            // Index into TurnOrder (0 to len-1)
}

// ActionStateData is what a squad can still do this turn. It is a component on
// the squad entity while the squad is in combat. Read and change it through the
// functions in actionstate.go.
type ActionStateData struct {
	HasActed          bool // True if squad attacked/used skill this turn
	MovementAllowance int  // Tiles of movement granted this turn
	MovementSpent     int  // Tiles of that allowance already used
}

// CombatFactionData links a squad to its faction during combat.
// This component is added to squad entities when they enter combat.
// Squad gains this component when entering combat, loses it when exiting.
type CombatFactionData struct {
	FactionID ecs.EntityID // Faction that owns this squad
}

// init registers the combat subsystem with the ECS component registry.
// This allows the combat package to self-register its components without
// game_main needing to know about combat internals.
func init() {
	common.RegisterSubsystem(func(em *common.EntityManager) {
		initCombatComponents(em)
		initCombatTags(em)
		factionView = em.World.CreateView(FactionTag)
		combatSquadView = em.World.CreateView(squadcore.SquadTag)
	})
}

// RemoveCombatMembership takes a squad out of combat: it removes the squad's
// faction membership and its action state, the two combat-only components
// AddSquadToFaction put on it. Called from combat-exit orchestration
// (combatlifecycle.cleanup and CombatService.TeardownCombat).
func RemoveCombatMembership(entity *ecs.Entity) {
	if entity == nil {
		return
	}
	if entity.HasComponent(FactionMembershipComponent) {
		entity.RemoveComponent(FactionMembershipComponent)
	}
	if entity.HasComponent(ActionStateComponent) {
		entity.RemoveComponent(ActionStateComponent)
	}
}

// initCombatComponents registers all combat-related components with the ECS manager.
func initCombatComponents(manager *common.EntityManager) {
	CombatFactionComponent = manager.World.NewComponent()
	TurnStateComponent = manager.World.NewComponent()
	ActionStateComponent = manager.World.NewComponent()
	FactionMembershipComponent = manager.World.NewComponent()
}

// initCombatTags creates tags for querying combat-related entities.
func initCombatTags(manager *common.EntityManager) {
	FactionTag = ecs.BuildTag(CombatFactionComponent)
	TurnStateTag = ecs.BuildTag(TurnStateComponent)
}
