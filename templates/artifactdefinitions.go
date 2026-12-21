package templates

import (
	"fmt"
	"log"
)

// ArtifactStatModifier defines one stat change an artifact applies.
type ArtifactStatModifier struct {
	Stat     string `json:"stat"`
	Modifier int    `json:"modifier"`
}

// Artifact tiers. A minor artifact is a set of stat modifiers; a major artifact
// is a behavior implemented in tactical/powers/artifacts.
const (
	ArtifactTierMinor = "minor"
	ArtifactTierMajor = "major"
)

// ArtifactDefinition is a static blueprint for an artifact loaded from JSON.
type ArtifactDefinition struct {
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	Description   string                 `json:"description"`
	Tier          string                 `json:"tier"`     // "minor" or "major"
	Behavior      string                 `json:"behavior"` // major artifact behavior key (empty for minor)
	StatModifiers []ArtifactStatModifier `json:"statModifiers,omitempty"`
}

// ArtifactRegistry is the global registry of all artifact definitions, keyed by artifact ID.
var ArtifactRegistry = make(map[string]*ArtifactDefinition)

// GetArtifactDefinition looks up an artifact by ID. Returns nil if not found.
func GetArtifactDefinition(id string) *ArtifactDefinition {
	return ArtifactRegistry[id]
}

// artifactDataFile is the JSON wrapper for artifact definitions.
type artifactDataFile struct {
	Artifacts []ArtifactDefinition `json:"artifacts"`
}

// LoadArtifactDefinitions reads the minor and major artifact files and replaces
// ArtifactRegistry. An ID may appear only once across both files.
func LoadArtifactDefinitions() error {
	registry := make(map[string]*ArtifactDefinition)
	files := []struct{ path, tier string }{
		{MinorArtifactDataPath, ArtifactTierMinor},
		{MajorArtifactDataPath, ArtifactTierMajor},
	}
	for _, f := range files {
		tier := f.tier
		loader := Loader[artifactDataFile]{
			Name:     tier + " artifacts",
			Path:     f.path,
			Validate: func(file *artifactDataFile) error { return validateArtifactFile(file, tier) },
		}
		artifactFile, err := loader.Load()
		if err != nil {
			return err
		}
		for i := range artifactFile.Artifacts {
			artifact := &artifactFile.Artifacts[i]
			// Major artifacts use their ID as the behavior key
			if artifact.Tier == ArtifactTierMajor && artifact.Behavior == "" {
				artifact.Behavior = artifact.ID
			}
			if _, exists := registry[artifact.ID]; exists {
				return fmt.Errorf("templates: validate artifacts: id %q is defined in both artifact files", artifact.ID)
			}
			registry[artifact.ID] = artifact
		}
	}
	ArtifactRegistry = registry
	log.Printf("[templates] artifacts loaded: %d definitions", len(registry))
	return nil
}
