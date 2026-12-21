package artifacts

import (
	"errors"
	"log"

	"game_main/tactical/powers/powercore"
	"game_main/templates"
)

// ArtifactBalanceConfig holds all artifact balance tuning values, loaded from JSON.
type ArtifactBalanceConfig struct {
	SaboteursHourglass SaboteursHourglassBalance `json:"saboteursHourglass"`
}

type SaboteursHourglassBalance struct {
	MovementReduction int `json:"movementReduction" balance:"count"`
}

// ArtifactBalance is the global artifact balance config, loaded at startup.
var ArtifactBalance ArtifactBalanceConfig

var artifactBalanceLoader = templates.Loader[ArtifactBalanceConfig]{
	Name:     "artifactbalance",
	Path:     templates.ArtifactBalanceConfigPath,
	Validate: validateArtifactBalance,
}

// LoadArtifactBalanceConfig reads artifact balance tuning values from JSON.
// Returns an error if the file is missing, unparseable, or fails validation —
// any of these silently zero out tuning values and produce no-op artifacts
// (e.g. Saboteur's Hourglass with MovementReduction = 0).
func LoadArtifactBalanceConfig() error {
	cfg, err := artifactBalanceLoader.Load()
	if err != nil {
		return err
	}
	ArtifactBalance = cfg
	log.Printf("[artifacts] artifact balance loaded")
	return nil
}

func validateArtifactBalance(cfg *ArtifactBalanceConfig) error {
	return errors.Join(powercore.ValidateBalanceRanges(cfg)...)
}
