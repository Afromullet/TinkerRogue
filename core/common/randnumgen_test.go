package common

import "testing"

func rollSome(s interface{ GetDiceRoll(int) int }) [6]int {
	var rolls [6]int
	for i := range rolls {
		rolls[i] = s.GetDiceRoll(1000)
	}
	return rolls
}

type gameStream struct{}

func (gameStream) GetDiceRoll(n int) int { return GetDiceRoll(n) }

func TestSeedGame_SameSeedSameRolls(t *testing.T) {
	SeedGame(77)
	first := rollSome(gameStream{})
	SeedGame(77)
	if second := rollSome(gameStream{}); second != first {
		t.Errorf("same seed gave different rolls: %v vs %v", first, second)
	}
	if GameSeed() != 77 {
		t.Errorf("GameSeed() = %d, want 77", GameSeed())
	}
	SeedGame(78)
	if other := rollSome(gameStream{}); other == first {
		t.Errorf("different seeds gave the same rolls: %v", other)
	}
}

func TestPrivateStream_DoesNotMoveTheGameStream(t *testing.T) {
	SeedGame(3)
	want := rollSome(gameStream{})

	SeedGame(3)
	private := NewStream(3)
	for i := 0; i < 100; i++ {
		private.RandomFloat()
		private.RandomInt(10)
	}
	if got := rollSome(gameStream{}); got != want {
		t.Errorf("drawing from a private stream moved the game stream: %v vs %v", got, want)
	}
}

func TestRestoreGameRNG_ContinuesTheSavedRun(t *testing.T) {
	SeedGame(2026)
	rollSome(gameStream{}) // play for a while
	seed, state, err := GameRNGState()
	if err != nil {
		t.Fatal(err)
	}
	want := rollSome(gameStream{}) // what the run rolls after the save

	SeedGame(999) // a new launch has a different seed
	if err := RestoreGameRNG(seed, state); err != nil {
		t.Fatal(err)
	}
	if got := rollSome(gameStream{}); got != want {
		t.Errorf("rolls after restore = %v, want %v", got, want)
	}
	if GameSeed() != 2026 {
		t.Errorf("GameSeed() after restore = %d, want 2026", GameSeed())
	}

	if err := RestoreGameRNG(seed, []byte("not a state")); err == nil {
		t.Error("expected an error for a corrupt RNG state")
	}
	if GameSeed() != 2026 {
		t.Errorf("a failed restore changed the seed to %d", GameSeed())
	}
}
