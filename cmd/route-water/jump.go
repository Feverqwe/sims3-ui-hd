package main

import "encoding/binary"

var stepX = [...]int{0, 1, 1, 1, 0, -1, -1, -1}
var stepZ = [...]int{-1, -1, 0, 1, 1, 1, 0, -1}

type waterGrid struct {
	width, height   int
	traversable     []byte
	restricted      []byte
	delta           [8]uint32
	staticJumpMasks bool
	openTiles       []byte
	tileColumns     int
	stopWindows     *waterStopWindows
}

func (grid *waterGrid) setDirections() {
	for i := range grid.delta {
		grid.delta[i] = uint32(stepX[i] + stepZ[i]*grid.width)
	}
	if grid.staticJumpMasks && grid.width >= 10 && grid.height >= 10 {
		grid.tileColumns = (grid.width - 2) / 8
		grid.openTiles = make([]byte, grid.tileColumns*((grid.height-2)/8))
	}
}

func (grid *waterGrid) restrictedAt(x, z int) bool {
	return uint(x) < uint(grid.width) && uint(z) < uint(grid.height) &&
		grid.restricted[z*grid.width+x] != 0
}

func (grid *waterGrid) walkableNeighbor(x, z int, direction uint8) bool {
	direction &= 7
	x += stepX[direction]
	z += stepZ[direction]
	if uint(x) >= uint(grid.width) || uint(z) >= uint(grid.height) {
		return false
	}
	index := z*grid.width + x
	return grid.traversable[index] != 0 && grid.restricted[index] == 0
}

func (grid *waterGrid) forcedNeighbor(x, z int, direction uint8) bool {
	if direction == 255 {
		return false
	}
	span := uint8(1 + (direction & 1))
	if grid.walkableNeighbor(x, z, direction-span) && !grid.walkableNeighbor(x, z, direction-span-1) {
		return true
	}
	if grid.walkableNeighbor(x, z, direction+span) && !grid.walkableNeighbor(x, z, direction+span+1) {
		return true
	}

	restricted := grid.restricted[z*grid.width+x] != 0
	direction &= 7
	if grid.restrictedAt(x+stepX[direction], z+stepZ[direction]) != restricted {
		return true
	}
	left, right := (direction-1)&7, (direction+1)&7
	return grid.restrictedAt(x+stepX[left], z+stepZ[left]) != restricted ||
		grid.restrictedAt(x+stepX[right], z+stepZ[right]) != restricted
}

// Interior cells have all eight neighbors, so their masks can be read using
// the same linear offsets as the jump. At the edges the stock bounds rules
// still apply to every neighbor independently.
func (grid *waterGrid) jumpForcedNeighbor(x, z int, index uint32, direction uint8) bool {
	if direction == 255 {
		return false
	}
	if x == 0 || z == 0 || x == grid.width-1 || z == grid.height-1 {
		return grid.forcedNeighbor(x, z, direction)
	}

	span := uint8(1 + (direction & 1))
	left := index + grid.delta[(direction-span)&7]
	if grid.traversable[left] != 0 && grid.restricted[left] == 0 {
		behind := index + grid.delta[(direction-span-1)&7]
		if grid.traversable[behind] == 0 || grid.restricted[behind] != 0 {
			return true
		}
	}
	right := index + grid.delta[(direction+span)&7]
	if grid.traversable[right] != 0 && grid.restricted[right] == 0 {
		behind := index + grid.delta[(direction+span+1)&7]
		if grid.traversable[behind] == 0 || grid.restricted[behind] != 0 {
			return true
		}
	}

	restricted := grid.restricted[index] != 0
	return (grid.restricted[index+grid.delta[direction&7]] != 0) != restricted ||
		(grid.restricted[index+grid.delta[(direction-1)&7]] != 0) != restricted ||
		(grid.restricted[index+grid.delta[(direction+1)&7]] != 0) != restricted
}

const waterOpenSpan = 6
const maxWaterOpenRay = 64

// An open span is six horizontal cells and a one-cell halo. With this
// layout none of the six cells can introduce a forced neighbor.
func (grid *waterGrid) openHorizontalSpan(x, z int, index uint32, direction uint8) bool {
	if z == 0 || z == grid.height-1 {
		return false
	}
	left := int(index) - 1
	if direction == 2 {
		if x == 0 || x+waterOpenSpan >= grid.width {
			return false
		}
	} else {
		if x < waterOpenSpan || x == grid.width-1 {
			return false
		}
		left = int(index) - waterOpenSpan
	}
	const openCells = 0x0101010101010101
	width := grid.width
	return binary.LittleEndian.Uint64(grid.traversable[left-width:]) == openCells &&
		binary.LittleEndian.Uint64(grid.traversable[left:]) == openCells &&
		binary.LittleEndian.Uint64(grid.traversable[left+width:]) == openCells &&
		binary.LittleEndian.Uint64(grid.restricted[left-width:]) == 0 &&
		binary.LittleEndian.Uint64(grid.restricted[left:]) == 0 &&
		binary.LittleEndian.Uint64(grid.restricted[left+width:]) == 0
}

// openTileSpan returns the number of cells remaining on an open tile
// in the requested cardinal direction. Tiles include a one-cell halo,
// so no cell inside the tile can introduce a forced neighbor.
func (grid *waterGrid) openTileSpan(x, z int, direction uint8) int {
	if uint(x-1) >= uint(grid.width-2) || uint(z-1) >= uint(grid.height-2) {
		return 0
	}
	tx, tz := (x-1)/8, (z-1)/8
	if tx >= grid.tileColumns || tz >= (grid.height-2)/8 {
		return 0
	}
	tile := tz*grid.tileColumns + tx
	if grid.openTiles[tile] == 0 {
		const openBytes = 0x0101010101010101
		grid.openTiles[tile] = 1
		start := tz*8*grid.width + tx*8
		for row := 0; row < 10; row++ {
			off := start + row*grid.width
			if binary.LittleEndian.Uint64(grid.traversable[off:]) != openBytes ||
				binary.LittleEndian.Uint16(grid.traversable[off+8:]) != 0x0101 ||
				binary.LittleEndian.Uint64(grid.restricted[off:]) != 0 ||
				binary.LittleEndian.Uint16(grid.restricted[off+8:]) != 0 {
				return 0
			}
		}
		grid.openTiles[tile] = 2
	}
	if grid.openTiles[tile] != 2 {
		return 0
	}
	switch direction {
	case 0:
		return ((z - 1) & 7) + 1
	case 2:
		return 8 - ((x - 1) & 7)
	case 4:
		return 8 - ((z - 1) & 7)
	default:
		return ((x - 1) & 7) + 1
	}
}

type waterStopRect struct {
	minX, maxX, minZ, maxZ int
}

type waterStopWindows [2]waterStopRect

func newWaterStopWindows(width, height int, endpoints [4]int32) waterStopWindows {
	var windows waterStopWindows
	for i := range windows {
		x, z := int64(endpoints[i*2]), int64(endpoints[i*2+1])
		windows[i] = waterStopRect{
			int(max(0, x-3)), int(min(int64(width-1), x+3)),
			int(max(0, z-3)), int(min(int64(height-1), z+3)),
		}
	}
	return windows
}

func (windows *waterStopWindows) firstCardinalStop(x, z, dx, dz, span int) int {
	first := span
	for _, r := range windows {
		if r.minX > r.maxX || r.minZ > r.maxZ {
			continue
		}
		var lo, hi int
		if dx != 0 {
			if z < r.minZ || z > r.maxZ {
				continue
			}
			lo, hi = r.minX-x, r.maxX-x
			if dx < 0 {
				lo, hi = -hi, -lo
			}
		} else {
			if x < r.minX || x > r.maxX {
				continue
			}
			lo, hi = r.minZ-z, r.maxZ-z
			if dz < 0 {
				lo, hi = -hi, -lo
			}
		}
		if hi >= 0 {
			first = min(first, max(0, lo))
		}
	}
	return first
}

// jump advances in linear index order, matching the game's wrap at a row edge.
// Diagonal moves check both cardinal continuations before walking farther.
func (grid *waterGrid) jump(goal, start uint32, direction uint8, tryBlockedStart bool, stop func(x, z int) bool) int32 {
	step := grid.delta[direction&7]
	size := uint32(len(grid.traversable))
	if tryBlockedStart {
		next := start + step
		if next < size && (start >= size || grid.traversable[start] == 0) {
			return int32(next)
		}
		return -1
	}

	batch := grid.staticJumpMasks && direction < 8 && direction&1 == 0

	for next := start + step; next < size && grid.traversable[next] != 0; next += step {
		if next == goal {
			return int32(next)
		}
		x := int(next % uint32(grid.width))
		z := int(next / uint32(grid.width))
		if batch {
			span := grid.openTileSpan(x, z, direction)
			if span == 0 && (direction == 2 || direction == 6) && grid.openHorizontalSpan(x, z, next, direction) {
				span = waterOpenSpan
			}
			if span > 0 {
				dx, dz := stepX[direction], stepZ[direction]
				if grid.stopWindows != nil || stop == nil {
					for span < maxWaterOpenRay {
						more := grid.openTileSpan(x+dx*span, z+dz*span, direction)
						if more == 0 {
							break
						}
						span += min(more, maxWaterOpenRay-span)
					}
					first := span
					if grid.stopWindows != nil {
						first = grid.stopWindows.firstCardinalStop(x, z, dx, dz, span)
					}
					difference, stride := goal-next, step
					if dx < 0 || dz < 0 {
						difference, stride = next-goal, -step
					}
					if difference < stride*uint32(first) && difference%stride == 0 {
						return int32(goal)
					}
					if first < span {
						return int32(next + step*uint32(first))
					}
				} else {
					for offset := 0; offset < span; offset++ {
						cell := next + step*uint32(offset)
						if cell == goal || stop != nil && stop(x+dx*offset, z+dz*offset) {
							return int32(cell)
						}
					}
				}
				next += step * uint32(span-1)
				continue
			}
		}

		if direction != 255 && stop != nil && stop(x, z) {
			return int32(next)
		}
		if grid.jumpForcedNeighbor(x, z, next, direction) || grid.restricted[next] != 0 {
			return int32(next)
		}
		if direction&1 != 0 &&
			(grid.jump(goal, next, (direction-1)&7, false, stop) >= 0 ||
				grid.jump(goal, next, (direction+1)&7, false, stop) >= 0) {
			return int32(next)
		}
	}
	return -1
}
