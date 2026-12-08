package game

import "math/rand"

var orthogonalDirs = [4]Coord{
	{X: 0, Y: -1},
	{X: 1, Y: 0},
	{X: 0, Y: 1},
	{X: -1, Y: 0},
}

// NextAIShot selects the next target cell using fair Hunt & Target tactics
// based solely on prior shot results (miss, hit, sunk) without inspecting hidden ships.
//
// In Target mode (when one or more unsunk ShotResultHit cells exist):
//  1. Prefer untargeted cells extending any contiguous horizontal or vertical run of >= 2 hits.
//  2. Otherwise, pick an untargeted orthogonal neighbor of any unsunk hit.
//
// In Hunt mode (no unsunk hits):
//  1. Prefer untargeted checkerboard-parity cells ((x+y)%2 == 0).
//  2. Fall back to any remaining untargeted cell.
func NextAIShot(shots map[Coord]ShotResult, rng *rand.Rand) (Coord, error) {
	if rng == nil {
		rng = NewCryptoSeededRNG()
	}

	if axisCandidates := collectAxisExtensionCandidates(shots); len(axisCandidates) > 0 {
		return axisCandidates[rng.Intn(len(axisCandidates))], nil
	}

	if neighborCandidates := collectHitNeighborCandidates(shots); len(neighborCandidates) > 0 {
		return neighborCandidates[rng.Intn(len(neighborCandidates))], nil
	}

	return pickHuntCell(shots, rng)
}

func isUntargeted(shots map[Coord]ShotResult, c Coord) bool {
	if !c.InBounds() {
		return false
	}
	_, targeted := shots[c]
	return !targeted
}

func addUniqueCandidate(seen map[Coord]bool, list []Coord, c Coord) []Coord {
	if !seen[c] {
		seen[c] = true
		list = append(list, c)
	}
	return list
}

// collectAxisExtensionCandidates scans rows and columns in deterministic order for contiguous
// runs of >= 2 unsunk hits and returns their open untargeted endpoints.
func collectAxisExtensionCandidates(shots map[Coord]ShotResult) []Coord {
	if len(shots) == 0 {
		return nil
	}

	seen := make(map[Coord]bool)
	var candidates []Coord

	// Horizontal runs along each row y.
	for y := 0; y < GridHeight; y++ {
		runStart := -1
		for x := 0; x <= GridWidth; x++ {
			isHit := x < GridWidth && shots[Coord{X: x, Y: y}] == ShotResultHit
			if isHit {
				if runStart == -1 {
					runStart = x
				}
				continue
			}
			if runStart != -1 && x-runStart >= 2 {
				left := Coord{X: runStart - 1, Y: y}
				if isUntargeted(shots, left) {
					candidates = addUniqueCandidate(seen, candidates, left)
				}
				right := Coord{X: x, Y: y}
				if isUntargeted(shots, right) {
					candidates = addUniqueCandidate(seen, candidates, right)
				}
			}
			runStart = -1
		}
	}

	// Vertical runs along each column x.
	for x := 0; x < GridWidth; x++ {
		runStart := -1
		for y := 0; y <= GridHeight; y++ {
			isHit := y < GridHeight && shots[Coord{X: x, Y: y}] == ShotResultHit
			if isHit {
				if runStart == -1 {
					runStart = y
				}
				continue
			}
			if runStart != -1 && y-runStart >= 2 {
				up := Coord{X: x, Y: runStart - 1}
				if isUntargeted(shots, up) {
					candidates = addUniqueCandidate(seen, candidates, up)
				}
				down := Coord{X: x, Y: y}
				if isUntargeted(shots, down) {
					candidates = addUniqueCandidate(seen, candidates, down)
				}
			}
			runStart = -1
		}
	}

	return candidates
}

// collectHitNeighborCandidates returns all untargeted orthogonal neighbors of unsunk hits
// in deterministic grid order.
func collectHitNeighborCandidates(shots map[Coord]ShotResult) []Coord {
	if len(shots) == 0 {
		return nil
	}

	seen := make(map[Coord]bool)
	var candidates []Coord

	for y := 0; y < GridHeight; y++ {
		for x := 0; x < GridWidth; x++ {
			c := Coord{X: x, Y: y}
			if shots[c] != ShotResultHit {
				continue
			}
			for _, d := range orthogonalDirs {
				n := Coord{X: c.X + d.X, Y: c.Y + d.Y}
				if isUntargeted(shots, n) {
					candidates = addUniqueCandidate(seen, candidates, n)
				}
			}
		}
	}

	return candidates
}

func pickHuntCell(shots map[Coord]ShotResult, rng *rand.Rand) (Coord, error) {
	parity := make([]Coord, 0, (GridWidth*GridHeight)/2)
	all := make([]Coord, 0, GridWidth*GridHeight)

	for y := 0; y < GridHeight; y++ {
		for x := 0; x < GridWidth; x++ {
			c := Coord{X: x, Y: y}
			if !isUntargeted(shots, c) {
				continue
			}
			all = append(all, c)
			if (x+y)%2 == 0 {
				parity = append(parity, c)
			}
		}
	}

	if len(parity) > 0 {
		return parity[rng.Intn(len(parity))], nil
	}
	if len(all) > 0 {
		return all[rng.Intn(len(all))], nil
	}
	return Coord{}, ErrNoUntargetedCells
}
