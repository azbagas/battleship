package game

import (
	"errors"
	"math/rand"
	"testing"
)

func TestNextAIShot_HuntUsesCheckerboardParity(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	shots := make(map[Coord]ShotResult)

	// Pick 50 hunt shots; all 50 even-parity cells should be chosen before any odd-parity cell.
	for i := 0; i < 50; i++ {
		c, err := NextAIShot(shots, rng)
		if err != nil {
			t.Fatalf("shot %d failed: %v", i, err)
		}
		if (c.X+c.Y)%2 != 0 {
			t.Fatalf("expected even parity cell during hunt phase, got (%d,%d) on shot %d", c.X, c.Y, i)
		}
		if _, dup := shots[c]; dup {
			t.Fatalf("selected duplicate cell (%d,%d)", c.X, c.Y)
		}
		shots[c] = ShotResultMiss
	}

	// Next shot should fall back to odd parity without error.
	oddCell, err := NextAIShot(shots, rng)
	if err != nil {
		t.Fatalf("expected odd-parity fallback cell, got error: %v", err)
	}
	if (oddCell.X+oddCell.Y)%2 == 0 {
		t.Fatalf("expected odd-parity fallback cell, got (%d,%d)", oddCell.X, oddCell.Y)
	}
}

func TestNextAIShot_TargetsOrthogonalNeighborOnSingleHit(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	shots := map[Coord]ShotResult{
		{X: 4, Y: 4}: ShotResultHit,
		{X: 4, Y: 3}: ShotResultMiss, // North blocked
	}

	allowed := map[Coord]bool{
		{X: 5, Y: 4}: true,
		{X: 4, Y: 5}: true,
		{X: 3, Y: 4}: true,
	}

	for i := 0; i < 20; i++ {
		c, err := NextAIShot(shots, rng)
		if err != nil {
			t.Fatalf("NextAIShot failed: %v", err)
		}
		if !allowed[c] {
			t.Fatalf("expected orthogonal neighbor of (4,4), got (%d,%d)", c.X, c.Y)
		}
	}
}

func TestNextAIShot_FollowsHorizontalAndVerticalAxes(t *testing.T) {
	rng := rand.New(rand.NewSource(99))

	// Horizontal run (2,5)-(3,5) with left end blocked by miss at (1,5) -> must shoot (4,5).
	hShots := map[Coord]ShotResult{
		{X: 1, Y: 5}: ShotResultMiss,
		{X: 2, Y: 5}: ShotResultHit,
		{X: 3, Y: 5}: ShotResultHit,
	}
	c, err := NextAIShot(hShots, rng)
	if err != nil {
		t.Fatalf("horizontal axis test failed: %v", err)
	}
	if c != (Coord{X: 4, Y: 5}) {
		t.Fatalf("expected (4,5) to extend horizontal run, got (%d,%d)", c.X, c.Y)
	}

	// Vertical run (6,2)-(6,3) -> must shoot (6,1) or (6,4).
	vShots := map[Coord]ShotResult{
		{X: 6, Y: 2}: ShotResultHit,
		{X: 6, Y: 3}: ShotResultHit,
	}
	for i := 0; i < 15; i++ {
		vc, err := NextAIShot(vShots, rng)
		if err != nil {
			t.Fatalf("vertical axis test failed: %v", err)
		}
		if vc != (Coord{X: 6, Y: 1}) && vc != (Coord{X: 6, Y: 4}) {
			t.Fatalf("expected (6,1) or (6,4) to extend vertical run, got (%d,%d)", vc.X, vc.Y)
		}
	}
}

func TestNextAIShot_HandlesAdjacentParallelShips(t *testing.T) {
	rng := rand.New(rand.NewSource(123))

	// Two parallel vertical ships touching horizontally:
	// Cruiser at (3,2)-(3,4) and Submarine at (4,2)-(4,4), with horizontal ends (2,2) & (5,2) missed.
	shots := map[Coord]ShotResult{
		{X: 2, Y: 2}: ShotResultMiss,
		{X: 5, Y: 2}: ShotResultMiss,
		{X: 3, Y: 2}: ShotResultHit,
		{X: 4, Y: 2}: ShotResultHit,
	}

	// Horizontal extension endpoints are blocked, so AI must fall back to vertical orthogonal neighbors.
	c, err := NextAIShot(shots, rng)
	if err != nil {
		t.Fatalf("adjacent ships fallback failed: %v", err)
	}
	allowed := map[Coord]bool{
		{X: 3, Y: 1}: true,
		{X: 3, Y: 3}: true,
		{X: 4, Y: 1}: true,
		{X: 4, Y: 3}: true,
	}
	if !allowed[c] {
		t.Fatalf("expected orthogonal fallback neighbor for adjacent ships, got (%d,%d)", c.X, c.Y)
	}
}

func TestNextAIShot_FullGameSimulation(t *testing.T) {
	for seed := int64(1); seed <= 50; seed++ {
		rng := rand.New(rand.NewSource(seed))
		fleet := GenerateRandomFleet(rng)
		board, err := NewBoard(fleet)
		if err != nil {
			t.Fatalf("seed %d: NewBoard failed: %v", seed, err)
		}

		turns := 0
		for !board.AllShipsSunk() {
			c, err := NextAIShot(board.Shots, rng)
			if err != nil {
				t.Fatalf("seed %d turn %d: NextAIShot failed: %v", seed, turns, err)
			}
			if _, err := board.FireShot(c); err != nil {
				t.Fatalf("seed %d turn %d: FireShot(%v) failed: %v", seed, turns, c, err)
			}
			turns++
			if turns > GridWidth*GridHeight {
				t.Fatalf("seed %d exceeded 100 shots", seed)
			}
		}

		if turns == 0 || turns >= 100 {
			t.Logf("seed %d finished in %d turns", seed, turns)
		}
	}
}

func TestNextAIShot_ReturnsErrorWhenBoardFull(t *testing.T) {
	shots := make(map[Coord]ShotResult, GridWidth*GridHeight)
	for y := 0; y < GridHeight; y++ {
		for x := 0; x < GridWidth; x++ {
			shots[Coord{X: x, Y: y}] = ShotResultMiss
		}
	}

	_, err := NextAIShot(shots, rand.New(rand.NewSource(1)))
	if !errors.Is(err, ErrNoUntargetedCells) {
		t.Fatalf("expected ErrNoUntargetedCells, got %v", err)
	}
}
