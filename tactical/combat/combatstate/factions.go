package combatstate

import (
	"fmt"
	"game_main/core/common"
	"game_main/core/coords"

	"github.com/bytearena/ecs"
)

// CreateCombatFaction creates a faction for a battle with no encounter attached.
// A player faction is assigned to Player 1.
func CreateCombatFaction(manager *common.EntityManager, name string, isPlayer bool) ecs.EntityID {
	playerID := 0
	playerName := ""
	if isPlayer {
		playerID = 1 // Default to Player 1 for single-player
		playerName = "Player 1"
	}
	return CreateFactionWithPlayer(manager, name, playerID, playerName, 0) // 0 = no encounter
}

// CreateFactionWithPlayer creates a faction with specific player assignment and encounter tracking
func CreateFactionWithPlayer(manager *common.EntityManager, name string, playerID int, playerName string, encounterID ecs.EntityID) ecs.EntityID {
	faction := manager.World.NewEntity()
	factionID := faction.GetID()

	isPlayerControlled := playerID > 0 // Derive from PlayerID

	faction.AddComponent(CombatFactionComponent, &FactionData{
		FactionID:          factionID,
		Name:               name,
		Mana:               100,
		MaxMana:            100,
		IsPlayerControlled: isPlayerControlled,
		PlayerID:           playerID,
		PlayerName:         playerName,
		EncounterID:        encounterID,
	})

	return factionID
}

// CreateStandardFactions creates a player faction and an enemy faction for an encounter.
// Returns (playerFactionID, enemyFactionID).
func CreateStandardFactions(manager *common.EntityManager, playerFactionName, enemyFactionName string, encounterID ecs.EntityID) (ecs.EntityID, ecs.EntityID) {
	playerFactionID := CreateFactionWithPlayer(manager, playerFactionName, 1, "Player 1", encounterID)
	enemyFactionID := CreateFactionWithPlayer(manager, enemyFactionName, 0, "", encounterID)
	return playerFactionID, enemyFactionID
}

// GetFactionData returns the FactionData for a faction, or nil if the faction
// does not exist.
func GetFactionData(factionID ecs.EntityID, manager *common.EntityManager) *FactionData {
	return common.GetComponentTypeByID[*FactionData](manager, factionID, CombatFactionComponent)
}

// AddSquadToFaction brings a squad into combat: it gives the squad its faction
// membership and its action state (both components on the squad entity) and puts
// it on the map at position. RemoveCombatMembership undoes all of it.
func AddSquadToFaction(manager *common.EntityManager, factionID, squadID ecs.EntityID, position coords.LogicalPosition) error {
	if GetFactionData(factionID, manager) == nil {
		return fmt.Errorf("faction %d not found", factionID)
	}

	squad := manager.FindEntityByID(squadID)
	if squad == nil {
		return fmt.Errorf("squad %d not found", squadID)
	}

	squad.AddComponent(FactionMembershipComponent, &CombatFactionData{
		FactionID: factionID,
	})

	// Add or update PositionComponent on squad entity
	if !manager.HasComponent(squadID, common.PositionComponent) {
		// Squad has no position yet - atomically add component and register
		manager.RegisterEntityPosition(squad, position)
	} else {
		// Squad already has position - move it atomically
		oldPos := common.GetComponentTypeByID[*coords.LogicalPosition](manager, squadID, common.PositionComponent)
		if oldPos != nil {
			// Use MoveEntity to synchronize position component and position system
			if err := manager.MoveEntity(squadID, squad, *oldPos, position); err != nil {
				return fmt.Errorf("failed to update squad position: %w", err)
			}
		}
	}

	EnsureActionState(squadID, manager)
	return nil
}
