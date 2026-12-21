package artifacts

import "github.com/bytearena/ecs"

// EquipmentData stores which artifacts are equipped on a squad.
// EquippedArtifacts holds up to MaxSlots artifact definition IDs. MaxSlots == 0
// means "fall back to the configured default" — see defaultMaxArtifactSlots in
// system.go. Persisted per-squad so future per-commander/per-squad slot
// variants (e.g. an artifact that grants +1 slot) can be supported without
// changing the global config read at every equip call.
type EquipmentData struct {
	EquippedArtifacts []string
	MaxSlots          int
}

// ArtifactInstanceInfo is a flat view of one copy of an artifact for GUI display.
// EquippedOn is the squad carrying that copy, or 0 if the copy is available.
type ArtifactInstanceInfo struct {
	DefinitionID  string
	EquippedOn    ecs.EntityID
	InstanceIndex int
}

// ArtifactInventoryData records which artifacts a player owns: how many copies of
// each. That is all it stores. Which squad carries a copy is recorded once, on
// the squad (EquipmentData); how many copies are available is owned minus the
// number of squads carrying one (IsArtifactAvailable, GetAllInstances).
type ArtifactInventoryData struct {
	Owned        map[string]int // artifact ID -> copies owned
	MaxArtifacts int
}

// ECS variables
var (
	EquipmentComponent         *ecs.Component
	ArtifactInventoryComponent *ecs.Component

	// equipmentTag finds every squad that carries artifacts.
	equipmentTag ecs.Tag
)
