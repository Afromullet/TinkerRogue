package worldgen

import (
	"log"
	"sort"

	"game_main/world/worldmapcore"
)

// Generator registry for algorithm selection
var generators = make(map[string]worldmapcore.MapGenerator)

// RegisterGenerator adds a new algorithm to the registry
func RegisterGenerator(gen worldmapcore.MapGenerator) {
	generators[gen.Name()] = gen
}

// GetGenerator retrieves algorithm by name from the registry, falling back to
// the default "rooms_corridors". Logs a warning when falling back from an
// unknown name so typos in save files or config don't silently swap the
// algorithm. Generators get their parameters from LoadConfig (config.go).
func GetGenerator(name string) worldmapcore.MapGenerator {
	if gen, ok := generators[name]; ok {
		return gen
	}
	log.Printf("worldgen: generator %q not registered; falling back to rooms_corridors (known: %v)",
		name, registeredNames())
	return generators["rooms_corridors"]
}

// registeredNames returns the sorted list of registered generator names.
func registeredNames() []string {
	names := make([]string, 0, len(generators))
	for n := range generators {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
