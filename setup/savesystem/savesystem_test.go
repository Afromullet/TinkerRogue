package savesystem

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"game_main/core/common"

	"github.com/bytearena/ecs"
)

// --- EntityIDMap tests ---

func TestEntityIDMap_RegisterAndRemap(t *testing.T) {
	idMap := NewEntityIDMap()

	idMap.Register(10, 100)
	idMap.Register(20, 200)
	idMap.Register(30, 300)

	if got := idMap.Remap(10); got != 100 {
		t.Errorf("Remap(10) = %d, want 100", got)
	}
	if got := idMap.Remap(20); got != 200 {
		t.Errorf("Remap(20) = %d, want 200", got)
	}
	if got := idMap.Remap(30); got != 300 {
		t.Errorf("Remap(30) = %d, want 300", got)
	}
}

func TestEntityIDMap_RemapZero(t *testing.T) {
	idMap := NewEntityIDMap()
	if got := idMap.Remap(0); got != 0 {
		t.Errorf("Remap(0) = %d, want 0", got)
	}
}

func TestEntityIDMap_RemapUnknown(t *testing.T) {
	idMap := NewEntityIDMap()
	idMap.Register(10, 100)

	if got := idMap.Remap(99); got != 0 {
		t.Errorf("Remap(99) = %d, want 0 (unmapped)", got)
	}
}

func TestEntityIDMap_RemapSlice(t *testing.T) {
	idMap := NewEntityIDMap()
	idMap.Register(1, 10)
	idMap.Register(2, 20)
	idMap.Register(3, 30)

	input := []ecs.EntityID{1, 2, 3, 99, 0}
	result := idMap.RemapSlice(input)

	expected := []ecs.EntityID{10, 20, 30, 0, 0}
	for i, v := range result {
		if v != expected[i] {
			t.Errorf("RemapSlice[%d] = %d, want %d", i, v, expected[i])
		}
	}
}

func TestEntityIDMap_Count(t *testing.T) {
	idMap := NewEntityIDMap()
	if got := idMap.Count(); got != 0 {
		t.Errorf("Count() = %d, want 0", got)
	}

	idMap.Register(1, 10)
	idMap.Register(2, 20)
	if got := idMap.Count(); got != 2 {
		t.Errorf("Count() = %d, want 2", got)
	}
}

// --- RemapStrict tests ---

func TestEntityIDMap_RemapStrict_Success(t *testing.T) {
	idMap := NewEntityIDMap()
	idMap.Register(10, 100)

	got, err := idMap.RemapStrict(10)
	if err != nil {
		t.Fatalf("RemapStrict(10) returned error: %v", err)
	}
	if got != 100 {
		t.Errorf("RemapStrict(10) = %d, want 100", got)
	}
}

func TestEntityIDMap_RemapStrict_Zero(t *testing.T) {
	idMap := NewEntityIDMap()

	got, err := idMap.RemapStrict(0)
	if err != nil {
		t.Fatalf("RemapStrict(0) returned error: %v", err)
	}
	if got != 0 {
		t.Errorf("RemapStrict(0) = %d, want 0", got)
	}
}

func TestEntityIDMap_RemapStrict_Unmapped(t *testing.T) {
	idMap := NewEntityIDMap()
	idMap.Register(10, 100)

	_, err := idMap.RemapStrict(99)
	if err == nil {
		t.Error("RemapStrict(99) should return error for unmapped non-zero ID")
	}
}

// --- LoadContext tests ---

func TestEntityIDMap_LoadContext(t *testing.T) {
	idMap := NewEntityIDMap()

	// Store data
	idMap.LoadContext["test_key"] = "test_value"

	// Retrieve data
	val, ok := idMap.LoadContext["test_key"]
	if !ok {
		t.Fatal("Expected LoadContext to contain 'test_key'")
	}
	if val != "test_value" {
		t.Errorf("LoadContext['test_key'] = %v, want 'test_value'", val)
	}

	// Delete data
	delete(idMap.LoadContext, "test_key")
	_, ok = idMap.LoadContext["test_key"]
	if ok {
		t.Error("Expected LoadContext to not contain 'test_key' after delete")
	}
}

// --- ValidateSaveFile tests ---

// TestValidateSaveFile_MissingFile guards the failure-safety invariant behind the
// in-session load: ValidateSaveFile must return an error (never panic, never nil) when
// no save exists, so SetupRoguelikeFromSave bails out BEFORE ResetWorld tears down a
// running game. The test's working directory (the package dir) has no "saves/" folder,
// so this exercises the missing-file path without touching any real save.
func TestValidateSaveFile_MissingFile(t *testing.T) {
	if HasSaveFile() {
		t.Skip("a save file exists in the test working directory; skipping missing-file check")
	}

	if err := ValidateSaveFile(); err == nil {
		t.Error("ValidateSaveFile() = nil, want error when no save file exists")
	}
}

// --- Chunk version detection tests ---

// fakeChunk is a minimal SaveChunk for exercising the version-mismatch check in
// isolation, without registering into the global chunk list (which is shared with
// the external round-trip tests in the same test binary).
type fakeChunk struct {
	id      string
	version int
}

func (c fakeChunk) ChunkID() string                                                 { return c.id }
func (c fakeChunk) ChunkVersion() int                                               { return c.version }
func (c fakeChunk) Save(*common.EntityManager) (json.RawMessage, error)             { return nil, nil }
func (c fakeChunk) Load(*common.EntityManager, json.RawMessage, *EntityIDMap) error { return nil }
func (c fakeChunk) RemapIDs(*common.EntityManager, *EntityIDMap) error              { return nil }

func TestCheckChunkVersions_Mismatch(t *testing.T) {
	chunks := []SaveChunk{fakeChunk{id: "x", version: 1}}
	envelope := SaveEnvelope{
		Chunks: map[string]chunkEnvelope{
			"x": {Version: 2, Data: json.RawMessage(`{}`)},
		},
	}

	err := checkChunkVersions(envelope, chunks)
	if err == nil {
		t.Fatal("checkChunkVersions() = nil, want version-mismatch error")
	}
	if !strings.Contains(err.Error(), "version mismatch") {
		t.Errorf("error = %q, want it to mention 'version mismatch'", err.Error())
	}
}

func TestCheckChunkVersions_Match(t *testing.T) {
	chunks := []SaveChunk{fakeChunk{id: "x", version: 2}}
	envelope := SaveEnvelope{
		Chunks: map[string]chunkEnvelope{
			"x": {Version: 2, Data: json.RawMessage(`{}`)},
		},
	}

	if err := checkChunkVersions(envelope, chunks); err != nil {
		t.Errorf("checkChunkVersions() = %v, want nil for matching versions", err)
	}
}

func TestCheckChunkVersions_AbsentChunkSkipped(t *testing.T) {
	// A chunk registered in code but not present in the save must not error —
	// it is simply not restored.
	chunks := []SaveChunk{fakeChunk{id: "x", version: 1}}
	envelope := SaveEnvelope{Chunks: map[string]chunkEnvelope{}}

	if err := checkChunkVersions(envelope, chunks); err != nil {
		t.Errorf("checkChunkVersions() = %v, want nil when chunk absent from save", err)
	}
}

// --- Checksum tests ---

func TestSaveEnvelope_ChecksumRoundTrip(t *testing.T) {
	envelope := SaveEnvelope{
		Version:   CurrentSaveVersion,
		Timestamp: "2026-02-22T14:30:00Z",
		Checksum:  "abc123",
		Chunks:    make(map[string]chunkEnvelope),
	}

	testData := map[string]string{"key": "value"}
	raw, _ := json.Marshal(testData)
	envelope.Chunks["test"] = chunkEnvelope{Version: 1, Data: raw}

	bytes, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var loaded SaveEnvelope
	if err := json.Unmarshal(bytes, &loaded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if loaded.Checksum != "abc123" {
		t.Errorf("Checksum = %s, want abc123", loaded.Checksum)
	}
}

func TestSaveEnvelope_ChecksumOmittedWhenEmpty(t *testing.T) {
	envelope := SaveEnvelope{
		Version:   CurrentSaveVersion,
		Timestamp: "2026-02-22T14:30:00Z",
		Chunks:    make(map[string]chunkEnvelope),
	}

	bytes, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	// Checksum field should be omitted from JSON when empty
	var raw map[string]json.RawMessage
	json.Unmarshal(bytes, &raw)
	if _, ok := raw["checksum"]; ok {
		t.Error("Expected checksum to be omitted when empty")
	}
}

// --- SaveEnvelope tests ---

func TestSaveEnvelope_MarshalUnmarshal(t *testing.T) {
	envelope := SaveEnvelope{
		Version:   CurrentSaveVersion,
		Timestamp: "2026-02-22T14:30:00Z",
		Chunks:    make(map[string]chunkEnvelope),
	}

	testData := map[string]string{"key": "value"}
	raw, _ := json.Marshal(testData)
	envelope.Chunks["test"] = chunkEnvelope{Version: 3, Data: raw}

	bytes, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var loaded SaveEnvelope
	if err := json.Unmarshal(bytes, &loaded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if loaded.Version != CurrentSaveVersion {
		t.Errorf("Version = %d, want %d", loaded.Version, CurrentSaveVersion)
	}
	if loaded.Timestamp != "2026-02-22T14:30:00Z" {
		t.Errorf("Timestamp = %s, want 2026-02-22T14:30:00Z", loaded.Timestamp)
	}
	ce, ok := loaded.Chunks["test"]
	if !ok {
		t.Fatal("Expected 'test' chunk to exist")
	}
	if ce.Version != 3 {
		t.Errorf("chunk version = %d, want 3", ce.Version)
	}
	if string(ce.Data) != string(raw) {
		t.Errorf("chunk data = %s, want %s", ce.Data, raw)
	}
}

func TestSaveEnvelope_MissingChunksAreSkipped(t *testing.T) {
	// Simulate loading a save file that has fewer chunks than registered
	envelope := SaveEnvelope{
		Version:   CurrentSaveVersion,
		Timestamp: "2026-02-22T14:30:00Z",
		Chunks: map[string]chunkEnvelope{
			"player": {Version: 1, Data: json.RawMessage(`{}`)},
			// "squads" chunk is missing
		},
	}

	_, existsPlayer := envelope.Chunks["player"]
	_, existsSquads := envelope.Chunks["squads"]

	if !existsPlayer {
		t.Error("Expected 'player' chunk to exist")
	}
	if existsSquads {
		t.Error("Expected 'squads' chunk to not exist (backward compatibility)")
	}
}

func TestSaveEnvelope_UnknownChunksPreserved(t *testing.T) {
	// Simulate a save file with a chunk type we don't recognize. Unknown chunk keys
	// must be preserved (permissive decoding — forward-compat for future chunks).
	rawJSON := `{
		"version": 2,
		"timestamp": "2026-02-22T14:30:00Z",
		"chunks": {
			"player": {"version": 1, "data": {"entityID": 1}},
			"future_feature": {"version": 1, "data": {"data": "something"}}
		}
	}`

	var envelope SaveEnvelope
	if err := json.Unmarshal([]byte(rawJSON), &envelope); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if _, ok := envelope.Chunks["future_feature"]; !ok {
		t.Error("Expected unknown 'future_feature' chunk to be preserved in raw form")
	}
}

// The save file carries the game stream, and loading puts it back, so the run
// continues with the rolls it would have made.
func TestSaveAndLoad_RestoreTheGameStream(t *testing.T) {
	// The save path is relative to the working directory.
	start, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(start) })
	em := common.NewEntityManager()

	nextRolls := func() [4]int {
		var rolls [4]int
		for i := range rolls {
			rolls[i] = common.GetDiceRoll(1000)
		}
		return rolls
	}

	common.SeedGame(4321)
	nextRolls() // play for a while
	if err := SaveGame(em); err != nil {
		t.Fatalf("SaveGame: %v", err)
	}
	want := nextRolls()

	common.SeedGame(1) // a later launch, seeded differently
	if err := LoadGame(em); err != nil {
		t.Fatalf("LoadGame: %v", err)
	}
	if got := nextRolls(); got != want {
		t.Errorf("rolls after load = %v, want %v", got, want)
	}
	if common.GameSeed() != 4321 {
		t.Errorf("GameSeed() after load = %d, want 4321", common.GameSeed())
	}
}
