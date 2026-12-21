// Package templates holds the generic gamedata loader (Loader[T]) and the
// DTOs, validators and registries for the gamedata files it owns.
//
// ReadGameData() loads those files in order; see registry.go for the
// load-order contract. Files owned by a domain package (perks, artifacts,
// combat balance, raid, map generation) are loaded by that package with the
// same Loader[T]. setup/gamedata.LoadGameData runs all of it once at boot and
// is the only caller that matters; registries are package-level globals
// consumed read-only after boot.
//
// Every file is required and validators return error, never panic.
//
// For the full gamedata reference and the procedure for adding a new gamedata
// JSON file, see resources/docs/project_documentation/Architecture/GAMEDATA_OVERVIEW.md.
package templates
