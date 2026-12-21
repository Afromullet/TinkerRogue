package artifacts

import (
	"errors"
	"fmt"
	"game_main/templates"
	"sort"

	"github.com/bytearena/ecs"
)

var behaviorRegistry = map[string]ArtifactBehavior{}

// RegisterBehavior adds a behavior to the global registry.
func RegisterBehavior(b ArtifactBehavior) {
	behaviorRegistry[b.BehaviorKey()] = b
}

// GetBehavior returns the behavior for the given key, or nil.
func GetBehavior(key string) ArtifactBehavior {
	return behaviorRegistry[key]
}

// IsRegisteredBehavior reports whether the given key names a registered
// artifact behavior. Used by the combat log to route messages to the
// [GEAR] prefix vs. the default perk prefix.
func IsRegisteredBehavior(key string) bool {
	_, ok := behaviorRegistry[key]
	return ok
}

// AllBehaviors returns all registered behaviors in deterministic order.
func AllBehaviors() []ArtifactBehavior {
	keys := make([]string, 0, len(behaviorRegistry))
	for k := range behaviorRegistry {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	result := make([]ArtifactBehavior, 0, len(keys))
	for _, k := range keys {
		result = append(result, behaviorRegistry[k])
	}
	return result
}

// activateBehavior runs the registered behavior's Activate with a ready context.
// It checks nothing about who is activating or what the target is; the validated
// entry point is ArtifactDispatcher.Activate.
func activateBehavior(behavior string, targetSquadID ecs.EntityID, ctx *BehaviorContext) error {
	b := GetBehavior(behavior)
	if b == nil {
		return fmt.Errorf("unknown behavior %q", behavior)
	}
	if !b.IsPlayerActivated() {
		return fmt.Errorf("behavior %q is not player-activated", behavior)
	}
	return b.Activate(ctx, targetSquadID)
}

// ValidateBehaviorCoverage checks that JSON definitions and behavior registrations
// are in sync: every behavior an artifact names has code behind it and the
// reverse. Returns nil when they match.
func ValidateBehaviorCoverage() error {
	var errs []error
	for id, def := range templates.ArtifactRegistry {
		if def.Behavior == "" {
			continue // minor artifact, no behavior expected
		}
		if GetBehavior(def.Behavior) == nil {
			errs = append(errs, fmt.Errorf("artifact %q declares behavior %q but no implementation is registered", id, def.Behavior))
		}
	}
	for key := range behaviorRegistry {
		found := false
		for _, def := range templates.ArtifactRegistry {
			if def.Behavior == key {
				found = true
				break
			}
		}
		if !found {
			errs = append(errs, fmt.Errorf("behavior %q is registered but no artifact definition references it", key))
		}
	}
	return errors.Join(errs...)
}
