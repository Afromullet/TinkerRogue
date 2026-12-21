package templates

// Asset-relative paths for every gamedata JSON file. All paths are resolved
// through AssetPath / config.AssetPath at load time. The first group is loaded by
// this package; the second is loaded by the package that owns the data's types,
// through Loader[T]. setup/gamedata.LoadGameData runs all of them in order.
const (
	GameConfigPath        = "gamedata/gameconfig.json"
	DifficultyConfigPath  = "gamedata/difficultyconfig.json"
	MonsterDataPath       = "gamedata/monsterdata.json"
	NameDataPath          = "gamedata/namedata.json"
	NodeDefinitionsPath   = "gamedata/nodeDefinitions.json"
	EncounterDataPath     = "gamedata/encounterdata.json"
	AIConfigPath          = "gamedata/aiconfig.json"
	PowerConfigPath       = "gamedata/powerconfig.json"
	OverworldConfigPath   = "gamedata/overworldconfig.json"
	InfluenceConfigPath   = "gamedata/influenceconfig.json"
	SpellDataPath         = "gamedata/spelldata.json"
	UnitSpellDataPath     = "gamedata/unitspells.json"
	MinorArtifactDataPath = "gamedata/minor_artifacts.json"
	MajorArtifactDataPath = "gamedata/major_artifacts.json"
	InitialSetupPath      = "gamedata/initialsetup.json"
)

const (
	PerkDataPath              = "gamedata/perkdata.json"              // tactical/powers/perks
	PerkBalanceConfigPath     = "gamedata/perkbalanceconfig.json"     // tactical/powers/perks
	ArtifactBalanceConfigPath = "gamedata/artifactbalanceconfig.json" // tactical/powers/artifacts
	CombatBalanceConfigPath   = "gamedata/combatbalanceconfig.json"   // tactical/combat/combatmath
	RaidConfigPath            = "gamedata/raidconfig.json"            // campaign/raid
	RaidArchetypesPath        = "gamedata/raidarchetypes.json"        // campaign/raid
	MapGenConfigPath          = "gamedata/mapgenconfig.json"          // world/worldgen and world/garrisongen, one section each
)
