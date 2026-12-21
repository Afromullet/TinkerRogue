# TinkerRogue Project Layout

**Last Updated:** 2026-07-02

Annotated package tree with file-level descriptions for key files. The project is organized into top-level domains: `core/` (ECS primitives), `tactical/` (in-battle systems), `campaign/` (overworld/raid strategic layer), `mind/` (AI and encounters), `world/` (map generation), `visual/` (rendering), `gui/` (UI modes and panels), plus supporting `templates/`, `setup/`, `testing/`, and `tools/` trees.

```
TinkerRogue/
├── core/                   # ECS primitives and global coordinate/position infrastructure
│   ├── common/             # Core ECS utilities, shared components
│   │   ├── ecsutil.go              # EntityManager, component access helpers (GetComponentType, GetComponentTypeByID)
│   │   ├── commoncomponents.go     # PositionComponent, AttributesComponent, NameComponent
│   │   ├── positionsystem.go       # GlobalPositionSystem (O(1) spatial grid, value-based map keys)
│   │   ├── grid_movement.go        # Shared Chebyshev flood-fill (used by commander + combat movement)
│   │   ├── playerdata.go           # Player state
│   │   ├── randnumgen.go           # Seeded RNG
│   │   └── resources.go            # Shared resource registration / subsystem init hooks
│   ├── config/             # Centralized game constants
│   │   └── config.go               # Map dimensions, debug flags, profiling toggles
│   └── coords/             # Coordinate management (CRITICAL - always use LogicalToIndex)
│       ├── cordmanager.go          # Global CoordManager singleton
│       └── position.go             # LogicalPosition, PixelPosition types
│
├── tactical/               # In-battle tactical gameplay systems
│   ├── squads/             # Squad system (REFERENCE ECS IMPLEMENTATION)
│   │   ├── squadcore/              # Squad components, queries, creation
│   │   │   ├── squadcomponents.go  # Pure data components (SquadData, SquadMemberData, ...)
│   │   │   ├── squadqueries.go     # Query functions (use package-level ECS Views)
│   │   │   ├── squadcreation.go    # CreateSquad (SquadSpec), unit placement, disposal
│   │   │   ├── squadlayout.go      # SquadLayout: footprint-aware placement for generated squads
│   │   │   ├── startingsquads.go   # StartingSquadRecipes: the starting squad types named in initialsetup.json
│   │   │   ├── squadmanager.go     # Manager helpers + ECS View singletons (init())
│   │   │   └── units.go            # buildUnit: the one unit builder; ApplyUnitComponents
│   │   ├── squadservices/          # Higher-level orchestration
│   │   │   └── unit_purchase_service.go
│   │   ├── squadcommands/          # Command pattern (validated editor operations; combat move undo)
│   │   │   ├── command.go, command_executor.go, command_helpers.go
│   │   │   ├── add_unit_command.go, remove_unit_command.go, move_unit_command.go
│   │   │   ├── purchase_unit_command.go, change_leader_command.go
│   │   │   ├── move_squad_command.go, rename_squad_command.go
│   │   ├── roster/                 # Squad + unit rosters (persistent player-owned collections)
│   │   │   ├── squadroster.go, unitroster.go, init.go
│   │   ├── unitdefs/               # Unit template data (enums, filters, templates)
│   │   │   ├── enums.go, filters.go, templates.go
│   │   └── unitprogression/        # Per-unit experience and leveling
│   │       ├── components.go, experience.go
│   │
│   ├── combat/             # Turn-based combat management
│   │   ├── combatcore/             # Combat loop, actions, movement
│   │   │   ├── turnmanager.go, combatactionsystem.go
│   │   │   ├── combatmovementsystem.go, combatprocessing.go
│   │   ├── combatstate/            # Combat ECS components, queries, action state, factions
│   │   │   ├── combatcomponents.go, combatqueries.go
│   │   │   ├── actionstate.go      # Per-squad action state (component on the squad) and its mutators
│   │   │   ├── factions.go         # Faction creation, lookup, AddSquadToFaction
│   │   ├── combatmath/             # Damage math, cover, targeting, balance config
│   │   │   ├── combatcalculation.go, combatcover.go, combattargeting.go, balanceconfig.go
│   │   ├── combatdisposal/         # Squad removal/disposal during combat (shared by combatcore + spells)
│   │   │   └── squad_removal.go
│   │   ├── combatservices/         # Combat service layer, power dispatch, AI interfaces
│   │   │   ├── combat_service.go, combat_power_dispatch.go, power_orchestrator.go
│   │   │   ├── combat_exit_controller.go, ai_interfaces.go, ai_coordinator.go
│   │   │   ├── turn_driver.go      # CombatService.EndTurn: the headless turn sequence
│   │   ├── combattypes/            # Shared combat types, perk callback hooks
│   │   │   ├── combattypes.go, perk_callbacks.go
│   │   └── battlelog/              # Battle recording and export
│   │       ├── battle_recorder.go, battle_summary.go, battle_export.go, combatlogging.go
│   │
│   ├── commander/          # Commander entities (player-controlled squad leaders)
│   │   ├── components.go           # CommanderData, ActionState, Roster
│   │   ├── movement.go             # Overworld movement
│   │   ├── queries.go              # Commander lookups
│   │   ├── roster.go               # Squad roster management
│   │   ├── turnstate.go            # Overworld turn tracking
│   │   ├── system.go               # Commander system logic
│   │   └── init.go                 # Subsystem registration
│   │
│   └── powers/             # Unified powers pipeline (spells, effects, artifacts, perks)
│       ├── powercore/              # Shared pipeline, context, logger, balance validation
│       │   ├── pipeline.go, context.go, logger.go, balancevalidate.go
│       ├── spells/                 # Spell casting system
│       │   ├── components.go, system.go, queries.go, init.go
│       │   ├── shapes.go           # AreaTiles: AoE geometry, clipped to the map
│       ├── effects/                # Active effects (buffs/debuffs applied by spells/artifacts)
│       │   ├── components.go, system.go, queries.go, init.go
│       ├── artifacts/              # Artifact inventory (owned counts), equipment, behaviors
│       │   ├── components.go, system.go, queries.go, init.go
│       │   ├── artifactinventory.go
│       │   ├── combatstate.go      # Per-battle charges and pending effects, as components on squads
│       │   ├── behavior.go, behaviors.go, dispatcher.go, registry.go
│       │   ├── context.go, balanceconfig.go
│       ├── perks/                  # Perk registry, behaviors, hooks, dispatcher
│       │   ├── components.go, system.go, queries.go, init.go
│       │   ├── behaviors_stateless.go, behaviors_per_round.go, behaviors_per_battle.go
│       │   ├── dispatcher.go, hooks.go, registry.go
│       │   ├── perkids.go, unithelpers.go, format.go, balanceconfig.go
│       └── progression/            # Commander-level progression library (perks/spells unlock pool)
│           ├── components.go, library.go, init.go
│
├── campaign/               # Strategic (out-of-battle) campaign layer
│   ├── overworld/          # Strategic overworld layer (tick-based)
│   │   ├── core/                   # Shared components, types, registry, walkability
│   │   │   ├── components.go, types.go, events.go, resources.go
│   │   │   ├── node_registry.go, walkability.go, config.go, utils.go
│   │   │   ├── logger.go, init.go
│   │   ├── ids/                    # Leaf sub-package: typed string IDs (FactionID, EncounterTypeID, ...)
│   │   │   └── ids.go              # (no deps on core or templates — breaks import cycles)
│   │   ├── tick/                   # Strategic turn clock (AdvanceTick)
│   │   │   ├── tickmanager.go, endturn.go, victory_test.go
│   │   ├── faction/                # NPC faction AI
│   │   │   ├── system.go, archetype.go, scoring.go
│   │   ├── threat/                 # Threat node growth
│   │   │   ├── system.go, queries.go
│   │   ├── influence/              # Influence radius system
│   │   │   ├── system.go, effects.go, queries.go
│   │   ├── node/                   # Unified node management (creation, lookups, validation)
│   │   │   ├── system.go, queries.go, validation.go
│   │   ├── garrison/               # Squads stationed at nodes (membership lives on the squad; SquadsAtNode is a query)
│   │   │   ├── system.go, queries.go, garrison_test.go
│   │   ├── victory/                # Win/loss conditions, checked by tick.AdvanceTick every tick
│   │   │   ├── system.go
│   │   └── overworldlog/           # Tick event recording & export
│   │       ├── overworld_recorder.go, overworld_summary.go, overworld_export.go
│   │
│   └── raid/               # Raid encounters (multi-floor garrison assaults)
│       ├── components.go, init.go, config.go, starters.go
│       ├── alert.go                # Alert level / detection
│       ├── archetypes.go           # Raid archetypes
│       ├── assignment.go           # Squad-to-floor assignment
│       ├── deployment.go           # Deployment orchestration
│       ├── floorgraph.go           # Floor graph / DAG navigation
│       ├── garrison.go             # Garrison raid linkage
│       ├── queries.go, resolvers.go, rewards.go
│       ├── raidencounter.go, raidrunner.go
│       └── recovery.go             # Post-raid cleanup
│
├── mind/                   # AI, encounter generation, combat lifecycle
│   ├── ai/                 # Utility AI decision-making
│   │   ├── ai_controller.go        # AI turn controller
│   │   └── action_evaluator.go     # Action scoring
│   ├── behavior/           # Threat analysis and danger painting
│   │   ├── threat_layers.go, threat_painting.go, threat_composite.go
│   │   ├── threat_combat.go, threat_positional.go, threat_support.go
│   │   ├── threat_queries.go, threat_constants.go
│   │   └── dangerlevel.go
│   ├── evaluation/         # Power and role evaluation
│   │   ├── power.go, power_config.go, roles.go
│   ├── encounter/          # Encounter system (overworld → tactical bridge)
│   │   ├── encounter_service.go    # Core service
│   │   ├── encounter_trigger.go    # Trigger conditions
│   │   ├── encounter_setup.go      # Enemy squad generation
│   │   ├── exit_hooks.go           # Combat-exit hook wiring
│   │   ├── resolvers.go, rewards.go, starters.go, types.go, validators.go
│   ├── combatlifecycle/    # Combat setup, teardown, rewards, casualties
│   │   ├── start.go, teardown.go, exit.go
│   │   ├── enrollment.go, casualties.go, reward.go
│   └── spawning/           # Automatic squad creation and composition
│       ├── squadscreation.go, composition.go, types.go, util.go
│
├── world/                  # Map generation and tile/biome infrastructure
│   ├── worldmapcore/       # Tile types, biome definitions, generator interface
│   │   ├── dungeongen.go, dungeontile.go, tileconfig.go
│   │   ├── gamemap_accessors.go    # GameMap accessor API (fields are unexported)
│   │   ├── biome.go, generator.go, GameMapUtil.go
│   │   └── *_test.go               # Headless GameMap/Rect/biome tests + helpers
│   ├── worldgen/           # Map generator algorithms and registry
│   │   ├── registry.go             # Generator registry (self-register via init())
│   │   ├── config.go               # LoadConfig: generator parameters from mapgenconfig.json + validators
│   │   ├── gen_cavern.go           # Cellular automata cavern generator
│   │   ├── gen_rooms_corridors.go  # BSP rooms + corridors
│   │   ├── gen_overworld.go        # Overworld map generator
│   │   ├── gen_helpers.go          # Shared generator helpers
│   │   └── generator_smoke_test.go, config_test.go # Invariants, determinism, config validation
│   └── garrisongen/        # Raid floor graph (multi-floor DAG)
│       ├── dag.go
│       ├── config.go               # LoadConfig: floor table from mapgenconfig.json (garrison_raid) + validator
│       └── roomtypes/      # Leaf sub-package: shared room-type ID constants
│
├── visual/                 # Rendering pipeline
│   ├── graphics/           # Graphics primitives (color matrices, shapes)
│   │   ├── colormatrix.go
│   ├── rendering/          # Batch rendering, viewport, caching
│   │   ├── rendering.go, quadbatch.go, renderingcache.go, viewport.go
│   ├── maprender/          # Map and tile rendering
│   │   ├── maprendering.go, tilerenderer.go
│   ├── combatrender/       # Combat overlays (squads, highlights, cover)
│   │   ├── squad_renderer.go, combatoverlays.go, squadhighlights.go, types.go
│   └── vfx/                # Visual effects (animators, renderers, factories)
│       ├── vx.go, vxfactory.go, vxhandler.go, animators.go, renderers.go
│
├── gui/                    # User interface (mode-based architecture)
│   ├── framework/          # Core mode infrastructure
│   │   ├── uimode.go               # UIMode interface
│   │   ├── basemode.go             # Common mode infrastructure
│   │   ├── modemanager.go          # Mode lifecycle & transitions
│   │   ├── modenames.go            # ModeName type and the mode-name constants
│   │   ├── modebuilder.go          # Declarative mode configuration
│   │   ├── coordinator.go          # GameModeCoordinator (two-context system)
│   │   ├── contextstate.go         # TacticalState, OverworldState (UI-only state)
│   │   ├── panelregistry.go        # Global panel type registry
│   │   ├── guiqueries.go           # ECS query abstraction (entry point)
│   │   ├── guiqueries_units.go, guiqueries_overworld.go, guiqueries_rendering.go
│   │   ├── actionmap.go            # Semantic ActionMap input
│   │   ├── inputaction.go, inputbinding.go, defaultbindings.go
│   │   └── submenu.go              # Submenu helper
│   ├── builders/           # UI construction helpers
│   │   ├── panels.go, panelspecs.go, layout.go
│   │   ├── dialogs.go, lists.go, widgets.go, selection_panel.go
│   ├── widgets/            # Widget utilities
│   │   ├── selection_panel_core.go # Selection panel core widget
│   │   └── textdisplay.go          # Text display widget
│   ├── specs/              # Layout specifications
│   │   └── layout.go               # Responsive layout configuration
│   ├── widgetresources/    # Shared UI resources
│   │   └── guiresources.go         # Fonts, images, colors
│   │
│   ├── guicombat/          # Combat mode (root) + combat subpackages
│   │   ├── combatmode.go, combat_mode_init.go, combat_mode_panels.go
│   │   ├── combat_panels_registry.go, combat_turn_flow.go
│   │   ├── combatanimation/        # Combat animation mode (attack playback)
│   │   │   ├── mode.go, registry.go, render.go, colors.go
│   │   ├── combatbase/             # Shared combat-mode deps, handlers, panel helpers
│   │   │   ├── deps.go, handler.go, panels.go
│   │   ├── combatinput/            # Combat input handling (movement, inspect, viz, debug)
│   │   │   ├── handler.go, inspect.go, viz.go, debug.go
│   │   └── combatvisualization/    # Threat/highlight visualization manager
│   │       ├── manager.go, threat.go
│   ├── guioverworld/       # Overworld mode
│   │   ├── overworldmode.go, overworld_panels_registry.go
│   │   ├── overworld_input_handler.go, overworld_action_handler.go
│   │   ├── overworld_renderer.go, overworld_formatters.go, overworld_deps.go
│   ├── guiexploration/     # Exploration mode
│   │   ├── explorationmode.go, exploration_panels_registry.go
│   ├── guinodeplacement/   # Node placement mode (overworld editor)
│   │   ├── nodeplacementmode.go, nodeplacement_panels_registry.go, nodeplacement_renderer.go
│   ├── guisquads/          # Squad editor, purchase, deployment, artifact modes
│   │   ├── squadeditormode.go, squadeditor_panels_registry.go
│   │   ├── squadeditor_grid.go, squadeditor_roster.go, squadeditor_perks.go, squadeditor_refresh.go
│   │   ├── unitpurchasemode.go, unitpurchase_panels_registry.go
│   │   ├── artifactmode.go, artifact_panels_registry.go, artifact_refresh.go
│   │   ├── commanderselector.go, squadselector.go, squadlists.go, squadcomponents.go
│   ├── guiraid/            # Raid mode
│   │   ├── raidmode.go, raid_panels_registry.go, raidstate.go
│   │   ├── deploy_panel.go, floormap_panel.go, floormap_renderer.go, summary_panel.go
│   ├── guiprogression/     # Progression mode (commander perk/spell unlocking)
│   │   ├── progressionmode.go, progression_panels_registry.go
│   │   ├── progression_controller.go, progression_refresh.go
│   ├── guiartifacts/       # Artifact management panel
│   │   ├── artifact_panel.go, artifact_handler.go, artifact_deps.go
│   ├── guispells/          # Spell casting panel
│   │   ├── spell_panel.go, spell_handler.go, spell_deps.go
│   ├── guiinspect/         # Unit inspection in combat
│   │   └── inspect_panel.go
│   ├── guiunitview/        # Unit detail view mode
│   │   ├── unitviewmode.go, unitview_panels_registry.go
│   └── guistartmenu/       # Start menu (Overworld vs Roguelike)
│       └── startmenu.go
│
├── input/                  # Input handling
│   └── cameracontroller.go         # WASD movement, diagonals, map scroll toggle
│
├── templates/              # Loader[T] + DTOs + validators for the gamedata it owns (15 files);
│                           # other files are loaded by their owning package with the same Loader[T]
│   ├── doc.go                      # Package overview, conventions
│   ├── registry.go                 # Globals + ReadGameData() phase orchestrator
│   ├── paths.go                    # *Path constants for every gamedata file (including those loaded by other packages)
│   ├── loader.go                   # Generic Loader[T] helper
│   ├── readdata.go                 # Orchestrated Read* functions per subsystem
│   ├── gameconfig.go               # Game-wide config loader + validator
│   ├── difficulty.go               # Difficulty scaling loader + validator
│   ├── artifactdefinitions.go      # Artifact loader + registry
│   ├── spelldefinitions.go         # Spell loader + registry
│   ├── unitspelldefinitions.go     # Unit-to-spell mapping loader
│   ├── initialsetup.go             # Initial commanders/squads/factions schema + validator
│   ├── format.go                   # Display formatting helpers (FormatSpellDetail, ...)
│   ├── schema_monster.go           # Monster + util + name DTOs
│   ├── schema_combat.go            # AI + power tuning DTOs
│   ├── schema_overworld.go         # Overworld + influence + node/encounter DTOs
│   ├── schema_game.go              # Game-config DTOs (root JSONGameConfig + subs)
│   ├── validate_shared.go          # Shared helpers (requiredRoles, markFound, etc.)
│   ├── validation.go               # Config validators (return error, never panic)
│   ├── validate_content.go         # Content validators: monsters, spells, artifacts, unit spells, cross-file references
│   └── namegen.go                  # Procedural name generation
│
├── setup/                  # Game configuration and save system
│   ├── gamedata/           # The one boot-time data load (no GUI imports; also used by the simulator)
│   │   ├── gamedata.go             # LoadGameData() error: ordered load steps for every gamedata file
│   │   └── references.go           # Checks of names owned by other packages (stats, shapes, perks, squad and faction types)
│   ├── gamesetup/          # Boot orchestration
│   │   ├── bootstrap.go            # Top-level bootstrap
│   │   ├── debug_artifacts.go      # Debug-only artifact seeding (DEBUG_MODE)
│   │   ├── ecsinit.go              # ECS world + subsystem init
│   │   ├── moderegistry.go         # GUI mode registration
│   │   ├── playerinit.go           # Player seeding
│   │   ├── initial_commanders.go   # Driven by initialsetup.json
│   │   ├── initial_squads.go       # Driven by initialsetup.json
│   │   ├── initial_factions.go     # Driven by initialsetup.json
│   │   ├── helpers.go, savehelpers.go
│   └── savesystem/         # Chunk-based save/load
│       ├── savesystem.go, idmap.go
│       └── chunks/                 # Per-domain save chunks
│           ├── commander_chunk.go, squad_chunk.go, gear_chunk.go
│           ├── map_chunk.go, player_chunk.go, progression_chunk.go, raid_chunk.go
│           └── shared_types.go
│
├── testing/                # Test fixtures
│   └── fixtures.go                 # Test fixtures (NewTestEntityManager, ...)
│
├── tools/                  # Development/analysis tools
│   ├── main.go                     # Unified tool launcher (dispatches to combat_analysis tools)
│   ├── combat_analysis/            # Combat analysis tool suite
│   │   ├── combat_balance/         # Combat balance analysis (CSV aggregation)
│   │   ├── combat_simulator/       # Combat simulation suites (duels, compositions, encounters, stress)
│   │   ├── combat_visualizer/      # Battle visualization
│   │   ├── report_compressor/      # Report compression
│   │   └── shared/                 # Shared battle-report types, loaders, math helpers
│   ├── benchmark_compare/          # Benchmark/profile diffing (Python script)
│   └── scripts/                    # Misc build/analysis scripts
│
└── game_main/              # Entry point
    ├── main.go                     # Game struct, loop, start menu
    └── setup.go                    # Mode-specific boot wiring
```

## Notes on Reorganization

- `common/`, `config/`, `coords/` now live under `core/`. `core/common/` gained `grid_movement.go` (shared flood-fill extracted from commander + combat movement).
- `overworld/` and `raid/` are now under `campaign/` (strategic layer split from tactical).
- `campaign/overworld/ids/` is a new leaf package of typed string IDs (FactionID, EncounterTypeID, ...) imported by both `campaign/overworld/core` and `templates` to break import cycles.
- `tactical/spells/`, `tactical/effects/` moved under `tactical/powers/` alongside `artifacts/`, `perks/`, `progression/`, and the shared `powercore/` pipeline. Perk behaviors are split by lifetime (`behaviors_stateless.go`, `behaviors_per_round.go`, `behaviors_per_battle.go`).
- `tactical/combat/` was split into domain subpackages (`combatcore`, `combatstate`, `combatmath`, `combatdisposal`, `combatservices`, `combattypes`, `battlelog`). `combatdisposal/` is a new leaf for squad removal, shared by `combatcore` and `powers/spells`. `balanceconfig.go` moved from `combatcore` to `combatmath`.
- `tactical/squads/` was split into `squadcore`, `squadservices`, `squadcommands`, `roster`, `unitdefs`, `unitprogression`.
- `world/worldmap/` was split into `worldmapcore/` (types), `worldgen/` (generators), and `garrisongen/` (garrison-specific pipelines).
- `visual/` gained `maprender/`, `combatrender/`, and `vfx/` subpackages.
- `gui/guicombat/` was split into subpackages: `combatanimation/`, `combatbase/`, `combatinput/`, `combatvisualization/`, with the mode shell remaining at the package root.
- `gui/` added `guiprogression/` (commander progression mode) and reorganized around per-mode `*_panels_registry.go` files driven by the shared `PanelRegistry`.
- `mind/` gained `combatlifecycle/` (start/teardown/exit pipeline) and `spawning/` (auto squad creation) alongside existing `ai/`, `behavior/`, `evaluation/`, `encounter/`.
- `savesystem/` moved under `setup/` and is fully chunk-based.
- `gamesetup/` moved under `setup/`.
- `tools/` was consolidated: the Go analysis tools live under `tools/combat_analysis/` (with a `shared/` helper package) behind a single launcher `tools/main.go`.
