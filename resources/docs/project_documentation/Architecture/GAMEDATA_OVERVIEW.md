# Game Data Overview

> **Updated 2026-12-13 (powers state is derived).** Three stored copies are gone; text below that describes them is out of date:
>
> - **Spell list.** `SpellBookData`/`SpellBookComponent` are deleted. `spells.GetSquadSpellIDs(squadID, manager)` computes the list each time: the leader's unit-type spells that the owning commander has unlocked. Mana is given by `spells.EnsureSquadMana` when a squad is created or enters combat. Saves no longer contain a spellbook.
> - **Artifacts.** The squad's `EquipmentData.EquippedArtifacts` is the only record of who carries what. `ArtifactInventoryData.Owned` is copies owned per artifact ID; a copy is available when fewer squads carry it than are owned (`SquadsCarrying`, `IsArtifactAvailable(inv, id, manager)`), so an artifact on a destroyed squad returns to the inventory. `ArtifactInstance` and `MarkArtifactEquipped/Available` are deleted; `UnequipArtifact(squadID, artifactID, manager)` no longer takes a player ID. The gear save chunk writes `owned` and still reads the old `ownedArtifacts` list.
> - **Artifact battle state.** `ArtifactChargeTracker` and `PendingEffectQueue` are deleted. Charges are `ArtifactChargeData` on the squad carrying the copy (so each copy has its own charge) and a deferred effect is `PendingArtifactEffectsData` on the squad it will hit, applied at that squad's turn start (`artifacts/combatstate.go`). `BehaviorContext` carries `SourceSquadID` instead of a tracker; `artifacts.ClearCombatState` runs at combat start and teardown; the GUI asks `CombatService.CanActivateArtifact(factionID, behaviorKey)`.
> - **Effects.** `ActiveEffect.Applied` records the change actually made and removal reverses exactly that. `effects.RemoveAllEffectsInWorld` cleans every unit at combat teardown.

**Last Updated:** 2026-05-16

The `assets/gamedata/` folder contains all JSON files that define game templates, tuning parameters, and configuration. Everything is loaded once at startup by `setup/gamedata.LoadGameData()`. `templates.ReadGameData()` loads the files `templates/` owns; files owned by a domain package (raid, perks, artifact and combat balance, map generation) are loaded by that package through the same `templates.Loader[T]`. See "Loading Order".

---

## File Categories

The JSON files fall into three broad groups:

### Template / Definition Files

These define the "what" of the game — the creatures, items, spells, perks, encounters, and map nodes that can exist.

| File | Purpose |
|------|---------|
| `monsterdata.json` | Unit templates for all recruitable and enemy creatures |
| `spelldata.json` | Spell definitions including damage, AoE shapes, buffs, and debuffs |
| `unitspells.json` | Maps unit types to the spell IDs they can cast as squad leaders |
| `consumabledata.json` | Consumable item templates (potions). **Currently unused** — reserved for future use |
| `creaturemodifiers.json` | Named stat modifier templates that can be applied to creatures. **Currently unused** — reserved for future use |
| `nodeDefinitions.json` | Overworld node types — threats, settlements, and fortresses |
| `encounterdata.json` | Encounter definitions tying factions to difficulty levels and squad compositions |
| `minor_artifacts.json` | Minor artifact definitions with passive stat modifiers |
| `major_artifacts.json` | Major artifact definitions with unique activated abilities |
| `perkdata.json` | Squad perk definitions — tier, category, roles, unlock cost, exclusivity |
| `raidarchetypes.json` | Named squad compositions used by the garrison-raid generator |

### Configuration / Tuning Files

These define the "how" — numerical tuning, AI weights, and difficulty scaling.

| File | Purpose |
|------|---------|
| `gameconfig.json` | Global player/commander/combat/display tuning — attributes, starting resources, roster limits, mana pool, hit/crit caps, tile size |
| `difficultyconfig.json` | Difficulty presets controlling combat intensity, AI competence, and encounter size |
| `aiconfig.json` | AI behavior weights per role and threat-calculation parameters |
| `powerconfig.json` | Squad power scoring — role multipliers, ability values, composition bonuses |
| `overworldconfig.json` | Overworld simulation tuning — threat growth, faction AI, victory conditions, strategy bonuses |
| `influenceconfig.json` | Influence system tuning — magnitude, synergy/competition bonuses, suppression multipliers |
| `mapgenconfig.json` | Procedural generator parameters for rooms-and-corridors, cavern, overworld, and garrison-raid layouts |
| `raidconfig.json` | Raid tuning — deploy/reserve limits, floor count, recovery percentages, alert thresholds, reward scaling |
| `perkbalanceconfig.json` | Per-perk numeric tuning values (multipliers, thresholds, bonuses) |
| `artifactbalanceconfig.json` | Per-artifact numeric tuning values for activated behaviors |
| `combatbalanceconfig.json` | Combat mechanic tuning (e.g., counterattack damage multiplier and hit penalty) |

### Name Generation

| File | Purpose |
|------|---------|
| `namedata.json` | Syllable pools and format template used by `templates/namegen` to produce unit names like "Karathos the Warrior" |

---

## Per-File Summaries

### monsterdata.json

Defines every unit type in the game. Each entry specifies a unit's name, sprite, base attributes (strength, dexterity, magic, leadership, armor, weapon), physical dimensions (width/height for multi-tile units), combat role (Tank, DPS, Support), attack type (MeleeRow, MeleeColumn, Ranged, Magic), attack range, movement speed, cover values, and per-stat growth rates (S through F).

### spelldata.json

Defines all spells available in the game. Each spell has an ID, mana cost, target type (single or AoE), and effect type (damage, buff, or debuff). Damage spells specify AoE shapes (Circle, Square, Line, Rectangle, Cone) with size parameters. Buff/debuff spells specify stat modifiers and durations. All spells include visual effect type and duration.

### unitspells.json

Maps each unit type to the spell IDs its squad can cast when that unit is the squad leader. Magic-focused units get powerful caster spells as their core identity; non-caster units get cheaper, thematic spells. Spell IDs reference entries in `spelldata.json`. At squad creation, the leader's spell list is filtered against the owning player's unlocked-spell library (see `tactical/powers/progression`) before being attached as `SpellBookComponent`.

### consumabledata.json

Defines consumable items (currently potions) with stat modifications and durations. **This file is present in the asset folder but not currently loaded at startup.**

### creaturemodifiers.json

Defines named stat modifier packages (Fast, Strong, Elusive, Dire, Sturdy) that can be applied to creatures to create variants. **This file is present in the asset folder but not currently loaded at startup.**

### nodeDefinitions.json

Defines all overworld node types organized into three categories: threat, settlement, and fortress. Threat nodes carry overworld behavior data (growth rate, influence radius, ability to spawn child nodes) and a faction ID. Settlement and fortress nodes represent player-buildable structures with resource costs (iron, wood, stone). Also defines a default fallback node.

### encounterdata.json

The largest configuration file, combining three concerns: faction-to-strategy mappings, difficulty level definitions, and encounter definitions. Factions are each assigned a strategy. Difficulty levels define power multipliers, squad counts, and unit count ranges. Encounter definitions tie a node ID to a specific encounter type with squad composition preferences (melee/ranged/magic), difficulty, tags, and faction.

### minor_artifacts.json

Defines minor artifacts — passive items that grant simple stat modifiers when equipped. Each artifact has an ID, name, description, and one or more stat modifiers (which can be positive or negative for trade-off effects).

### major_artifacts.json

Defines major artifacts — powerful items with unique activated abilities rather than passive stat bonuses. Each artifact has an ID, name, description, and tier. The actual behavior logic is implemented in code (`tactical/powers/artifacts/behaviors.go`), keyed by the artifact ID.

### perkdata.json

Defines all squad perks. Each perk has an `id`, `name`, `description`, `tier`, `category`, a list of `roles` it is eligible for, a list of `exclusiveWith` perks it cannot be equipped alongside, and an `unlockCost` (skill points). Behavior logic is implemented in `tactical/powers/perks/behaviors.go`, dispatched via the perk registry. Loaded by `perks.LoadPerks` (path `gamedata/perkdata.json`).

### raidarchetypes.json

Named squad compositions used by the garrison-raid generator when populating rooms and reserves. Each archetype specifies a list of units with monster type, 3×3 grid position, size, and leader flag, plus a list of `preferredRooms`. Loaded by `raid.LoadArchetypeData` in the game_main bootstrap.

### gameconfig.json

Global tuning for the player and core combat. Covers player starting attributes and resources, roster size limits, commander movement/cost/starting-mana, faction-AI starting resources, combat constants (default movement, attack range, hit rate caps, crit/dodge caps, capacity, magic resist, crit damage bonus), and display constants (tile pixels, scale factor, padding, zoom, map dimensions). Exposed at runtime as `templates.GameConfig`.

### difficultyconfig.json

Defines global difficulty presets. Each preset specifies multipliers for combat intensity, overworld pressure, and AI competence, plus an encounter-size offset. Also specifies the default difficulty.

### aiconfig.json

Controls AI decision-making during tactical combat. Defines threat-calculation parameters (flanking range, isolation threshold, retreat threshold), per-role behavior weights (meleeWeight, supportWeight) that control how the AI positions units, support-layer configuration (heal radius), and shared weights for ranged and positional scoring.

### powerconfig.json

Defines the squad power rating formula used for encounter balancing and army composition scoring. Includes evaluation profiles (offensive/defensive/utility weight distribution), per-role power multipliers, ability power values, composition diversity bonuses, and a leader bonus multiplier.

### overworldconfig.json

The primary tuning file for the overworld simulation layer. Covers threat growth (containment, max intensity, child-node spawning), faction AI tick duration and territory limits, strength thresholds, victory/loss conditions, faction intent scoring formulas, threat spawn probabilities, map dimensions, player node placement limits, and per-strategy scoring bonuses.

### influenceconfig.json

Tunes the influence propagation system on the overworld map. Controls base magnitude, default player-node influence values, and three interaction types: synergy (friendly overlap bonus), competition (enemy overlap penalty), and suppression (player nodes countering threat influence, with per-node-type multipliers).

### mapgenconfig.json

Required. This file is the only source of generator parameters; there are no code defaults. Provides parameters for the `rooms_corridors`, `cavern`, `overworld`, and `garrison_raid` generators (room sizes, density thresholds, noise scales, POI counts, garrison room-size bounds, etc.).

### raidconfig.json

All raid tuning parameters: max deployable squads per encounter, default floor count, reserves per floor, recovery percentages (deployed / reserve / rest-room), alert-level thresholds and reserve-activation flags, and per-room reward scaling (gold, XP, arcana, skill). Loaded by `raid.LoadRaidConfig`.

### perkbalanceconfig.json

Per-perk tuning values keyed by camelCase perk name. Each entry carries only the numeric fields that specific perk needs (e.g., `braceForImpact.coverBonus`, `executionersInstinct.hpThreshold` + `critBonus`). Loaded into `perks.PerkBalance` at startup; behaviors reference `PerkBalance.*` instead of hardcoded constants.

### artifactbalanceconfig.json

Per-artifact tuning values for activated behaviors (e.g., `saboteursHourglass.movementReduction`). Loaded into `artifacts.ArtifactBalance`.

### combatbalanceconfig.json

Combat mechanic tuning — currently contains the counterattack `damageMultiplier` and `hitPenalty`. Loaded into `combatcore.CombatBalance`.

### namedata.json

Configures the procedural name generator: a format template (`{name} the {type}`), syllable-count bounds, and one or more named pools (currently just `default`) of prefix / middle / suffix syllables. Used wherever a unit is created with a display name.

---

## Cross-File Relationships

Several files reference shared identifiers that must stay in sync:

- **Faction IDs** — `nodeDefinitions.json` assigns a `factionId` to each threat node. `encounterdata.json` maps these same faction IDs to strategies and encounter definitions. `overworldconfig.json` defines strategy scoring bonuses referenced by the strategy names in `encounterdata.json`.

- **Role names** — `monsterdata.json` assigns each unit a `role` (Tank, DPS, Support). Both `aiconfig.json` (behavior weights) and `powerconfig.json` (power multipliers) define entries keyed by these same role names. `perkdata.json` also keys perk eligibility by these role names.

- **Node IDs** — `nodeDefinitions.json` defines node IDs (e.g., `necromancer`, `banditcamp`, `watchtower`). `encounterdata.json` uses these as encounter definition IDs. `influenceconfig.json` references player node type IDs in its suppression multipliers.

- **Strategy names** — `encounterdata.json` assigns each faction a strategy (e.g., `Defensive`, `Expansionist`). `overworldconfig.json` defines scoring bonuses for each of these strategy names.

- **Unit type names** — `monsterdata.json` defines unit type names (e.g., `Knight`, `Wizard`). `unitspells.json` and `raidarchetypes.json` use these same names to assign spells and populate garrison squads.

- **Spell IDs** — `spelldata.json` defines spell IDs (e.g., `fireball`, `war_cry`). `unitspells.json` references these IDs to define which spells each unit type can cast as a squad leader. Spells unlocked in `perkdata.json` / progression gate whether a spell actually makes it into a squad's `SpellBookComponent`.

- **Artifact IDs** — `major_artifacts.json` / `minor_artifacts.json` define artifact IDs. `artifactbalanceconfig.json` keys tuning values by artifact-specific names. The behavior registry in `tactical/powers/artifacts/behaviors.go` keys handlers by artifact ID.

- **Perk IDs** — `perkdata.json` defines perk IDs. `perkbalanceconfig.json` keys tuning values by camelCase perk name. The behavior registry in `tactical/powers/perks/behaviors.go` keys handlers by perk ID and registers hook entries into the dispatcher.

- **Archetype room types** — `raidarchetypes.json` uses `preferredRooms` strings that must match garrison room-type constants in `world/garrisongen/roomtypes` (e.g., `barracks`, `guard_post`, `mage_tower`). `mapgenconfig.json` also keys per-room size bounds by the same names, and `templates/validation.go` references the same `roomtypes.Valid` set for validation.

- **Ability names** — `powerconfig.json` defines ability values (e.g., `Rally`, `Heal`, `Fireball`). These are referenced by the power calculation system when evaluating squad strength.

---

## Adding a New Gamedata File

Rewritten 2026-12-13. Every gamedata file follows one recipe, whether `templates/` or a domain package owns it.

**Who owns the file.** If the types are plain data read by several packages, the file belongs in `templates/`. If one package owns the concept (perks, raid, a map generator), that package keeps the types and loads the file itself. Either way the mechanics are the same.

1. **Path constant**: add a `*Path = "gamedata/yourfile.json"` constant in `templates/paths.go`. All paths live there, including those loaded by other packages.
2. **Type**: the struct the JSON is parsed into, with JSON tags. In `templates/` it goes in the matching `schema_*.go`; in a domain package it is that package's own type. Do not write a DTO plus a second runtime struct and copy between them.
3. **Validator**: a function returning `error` (never `panic`). It must reject anything the code would otherwise need a default for; a section left out of the file parses as zeros, and zeros must not pass.
4. **Loader**: a `templates.Loader[T]{Name, Path, Validate}` value and a `Read*`/`Load*() error` function that calls it and stores the result. Do not set `Optional`; every file is required.
5. **Load step**: for a `templates/` file, add the function to `ReadGameData()` in `templates/registry.go` in the right phase. For a domain package's file, add a row to `loadSteps` in `setup/gamedata/gamedata.go`.
6. **Names owned elsewhere**: if the file refers to something another package owns (a unit type, a stat name, a perk ID, a room type), check it against that package: in the owner after load (as `raid.ValidateRaidReferences` does) or in `setup/gamedata/references.go`. Do not copy the list of valid names.
7. **Tests**: a test that needs the data calls `testfx.UseRealAssets()` and the loader in `TestMain`. There are no code defaults to fall back on.

**Do not add bespoke loaders.** `Loader[T]` is the contract that unifies error semantics and logging.

---

## Loading Order

`setup/gamedata.LoadGameData() error` is the one boot-time load. It runs these steps in order and returns the first error; `main` is the only place that turns it into `log.Fatalf`. The combat simulator calls the same function.

1. `templates.ReadGameData()`, which loads the 15 files `templates/` owns:
   1. `gameconfig.json`: global tuning, loaded first; its `combat` and `display` sections are assigned to `config.Combat` and `config.Display`
   2. `difficultyconfig.json`
   3. `monsterdata.json`
   4. `namedata.json`
   5. `nodeDefinitions.json`
   6. `encounterdata.json`: validated against node definitions
   7. `aiconfig.json`
   8. `powerconfig.json`
   9. `overworldconfig.json`
   10. `influenceconfig.json`
   11. `spelldata.json`
   12. `unitspells.json`: after spells and monsters, so spell IDs and unit types can be checked
   13. `minor_artifacts.json` and `major_artifacts.json`
   14. `initialsetup.json`: last
   15. cross-file checks inside `templates` (starting spells exist, fallback positions are on the map)
2. `coords.ApplyDisplayConfig()`: rebuilds the coordinate manager from the loaded display section
3. `unitdefs.InitUnitTemplatesFromJSON`: unit templates from the monster data (growth grades checked here)
4. `perkdata.json`: `perks.LoadPerkDefinitions`
5. `perkbalanceconfig.json`: `perks.LoadPerkBalanceConfig`
6. `artifactbalanceconfig.json`: `artifacts.LoadArtifactBalanceConfig`
7. `combatbalanceconfig.json`: `combatmath.LoadCombatBalanceConfig`
8. `raidarchetypes.json`: `raid.LoadArchetypeData`
9. `raidconfig.json`: `raid.LoadRaidConfig`
10. `mapgenconfig.json`: `worldgen.LoadConfig` (sections `rooms_corridors`, `cavern`, `overworld`) and `garrisongen.LoadConfig` (section `garrison_raid`)
11. Checks across files: every perk and artifact has a behavior, names owned by other packages resolve (`setup/gamedata/references.go`), raid references resolve (`raid.ValidateRaidReferences`), the node registry is consistent

Every file is required. A failure names the step and the file, for example `load game data: combat balance: templates: validate combat balance: …`.
