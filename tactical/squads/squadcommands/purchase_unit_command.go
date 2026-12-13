package squadcommands

import (
	"fmt"
	"game_main/core/common"
	"game_main/tactical/squads/squadservices"
	"game_main/tactical/squads/unitdefs"

	"github.com/bytearena/ecs"
)

// PurchaseUnitCommand purchases a unit and adds it to the player's roster
type PurchaseUnitCommand struct {
	entityManager *common.EntityManager
	service       *squadservices.UnitPurchaseService
	playerID      ecs.EntityID
	unitTemplate  unitdefs.UnitTemplate
	costPaid      int // set by Execute, shown by Description
}

// NewPurchaseUnitCommand creates a new purchase unit command
func NewPurchaseUnitCommand(
	manager *common.EntityManager,
	service *squadservices.UnitPurchaseService,
	playerID ecs.EntityID,
	unitTemplate unitdefs.UnitTemplate,
) *PurchaseUnitCommand {
	return &PurchaseUnitCommand{
		entityManager: manager,
		service:       service,
		playerID:      playerID,
		unitTemplate:  unitTemplate,
	}
}

// Validate checks if the unit can be purchased
func (cmd *PurchaseUnitCommand) Validate() error {
	if cmd.playerID == 0 {
		return fmt.Errorf("invalid player ID")
	}

	// Use service to validate purchase
	validation := cmd.service.CanPurchaseUnit(cmd.playerID, cmd.unitTemplate)
	if !validation.CanPurchase {
		return fmt.Errorf("cannot purchase unit: %s", validation.Error)
	}

	return nil
}

// Execute performs the unit purchase
func (cmd *PurchaseUnitCommand) Execute() error {
	// Use service for entire transaction
	result := cmd.service.PurchaseUnit(cmd.playerID, cmd.unitTemplate)

	if !result.Success {
		return fmt.Errorf("purchase failed: %s", result.Error)
	}
	cmd.costPaid = result.CostPaid
	return nil
}

// Description returns a human-readable description
func (cmd *PurchaseUnitCommand) Description() string {
	return fmt.Sprintf("Purchase %s for %d gold", cmd.unitTemplate.UnitType, cmd.costPaid)
}
