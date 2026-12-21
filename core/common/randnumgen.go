package common

import (
	crand "crypto/rand"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"time"
)

// RNG policy (one game stream, private streams for everything else):
//
//   - The game stream decides everything the simulation rolls: combat, AI,
//     spawning, the overworld, raids, names, experience. It is seeded once, by
//     SeedGame, at boot (or by a tool or test that wants a fixed run). Its seed
//     and position are written to the save file.
//   - Anything that is not the simulation takes its own Stream from NewStream:
//     a map generator (seeded from its config, or from NextSeed), tile image
//     variety, visual effects. Drawing from a private stream never moves the
//     game stream, so a fire effect on screen cannot change a dice roll.
//
// Nothing may reseed the game stream as a side effect.

// Stream is one independent source of random numbers.
type Stream struct {
	src *rand.PCG
	r   *rand.Rand
}

// NewStream returns a stream that produces the same sequence for the same seed.
func NewStream(seed uint64) *Stream {
	src := rand.NewPCG(seed, seed)
	return &Stream{src: src, r: rand.New(src)}
}

// GetDiceRoll returns a random number between 1 and num (inclusive).
// If num <= 0, returns 1.
func (s *Stream) GetDiceRoll(num int) int {
	if num <= 0 {
		return 1
	}
	return s.r.IntN(num) + 1
}

// GetRandomBetween returns a random number between low and high (inclusive).
// If low > high, they are swapped.
func (s *Stream) GetRandomBetween(low int, high int) int {
	if low > high {
		low, high = high, low
	}
	if low == high {
		return low
	}
	return low + s.r.IntN(high-low+1)
}

// RandomInt returns a random integer in the range [0, n). Returns 0 if n <= 0.
func (s *Stream) RandomInt(n int) int {
	if n <= 0 {
		return 0
	}
	return s.r.IntN(n)
}

// RandomFloat returns a random float64 in the range [0.0, 1.0).
func (s *Stream) RandomFloat() float64 {
	return s.r.Float64()
}

// NextSeed draws a seed for a new private stream. The new stream is then a
// function of this stream's seed, so it is reproducible without sharing state.
func (s *Stream) NextSeed() uint64 {
	return s.r.Uint64()
}

// game is the game stream. It starts from a fixed seed so that package-init code
// and tests that never call SeedGame behave the same on every run; the game
// itself always calls SeedGame at boot.
var (
	gameSeed uint64 = 1
	game            = NewStream(gameSeed)
)

// SeedGame restarts the game stream from seed. Call it once at boot, or at the
// start of a simulated run or a test that needs fixed rolls.
func SeedGame(seed uint64) {
	gameSeed = seed
	game = NewStream(seed)
}

// GameSeed returns the seed the game stream was last started from.
func GameSeed() uint64 {
	return gameSeed
}

// NewEntropySeed returns a seed that differs on every call, for a normal launch.
func NewEntropySeed() uint64 {
	var buf [8]byte
	if _, err := crand.Read(buf[:]); err != nil {
		return uint64(time.Now().UnixNano())
	}
	return binary.LittleEndian.Uint64(buf[:])
}

// GameRNGState returns the game stream's seed and its current position, for the
// save file.
func GameRNGState() (seed uint64, state []byte, err error) {
	state, err = game.src.MarshalBinary()
	if err != nil {
		return 0, nil, fmt.Errorf("failed to read the RNG state: %w", err)
	}
	return gameSeed, state, nil
}

// RestoreGameRNG puts the game stream back where GameRNGState found it, so play
// after a load continues the saved run's sequence.
func RestoreGameRNG(seed uint64, state []byte) error {
	restored := NewStream(seed)
	if err := restored.src.UnmarshalBinary(state); err != nil {
		return fmt.Errorf("failed to restore the RNG state: %w", err)
	}
	gameSeed = seed
	game = restored
	return nil
}

// NextSeed draws a seed for a private stream from the game stream.
func NextSeed() uint64 { return game.NextSeed() }

// GetDiceRoll returns a random number between 1 and num (inclusive) from the
// game stream. If num <= 0, returns 1.
func GetDiceRoll(num int) int { return game.GetDiceRoll(num) }

// GetRandomBetween returns a random number between low and high (inclusive)
// from the game stream. If low > high, they are swapped.
func GetRandomBetween(low int, high int) int { return game.GetRandomBetween(low, high) }

// RandomInt returns a random integer in the range [0, n) from the game stream.
func RandomInt(n int) int { return game.RandomInt(n) }

// RandomFloat returns a random float64 in the range [0.0, 1.0) from the game stream.
func RandomFloat() float64 { return game.RandomFloat() }
