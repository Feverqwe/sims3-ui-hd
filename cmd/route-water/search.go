package main

import "math"

type waterCell struct {
	x, z int
}

type waterEdgeCost func(from, to uint32) float64
type waterJumpObserver func(start uint32, direction uint8, result int32)
type waterHeapObserver func(operation uint32, entry waterOpenNode, index int)

type waterNode struct {
	parent uint32
	cost   float32
}

type waterOpenNode struct {
	cell     uint32
	priority float32
}

type waterOpen []waterOpenNode

func (open waterOpen) moveUp(hole, first int, node waterOpenNode) {
	for hole > first {
		parent := (hole - 1) / 2
		if open[parent].priority <= node.priority {
			break
		}
		open[hole] = open[parent]
		hole = parent
	}
	open[hole] = node
}

func (open waterOpen) moveDown(hole, length int, node waterOpenNode) {
	for left := hole*2 + 1; left < length; left = hole*2 + 1 {
		child := left
		// The stock heap takes the right child when both priorities are equal.
		if left+1 < length && open[left+1].priority <= open[left].priority {
			child = left + 1
		}
		open[hole] = open[child]
		hole = child
	}
	open.moveUp(hole, 0, node)
}

func (open *waterOpen) push(node waterOpenNode) {
	*open = append(*open, node)
	(*open).moveUp(len(*open)-1, 0, node)
}

func (open *waterOpen) pop() {
	last := len(*open) - 1
	if last > 0 {
		(*open).moveDown(0, last, (*open)[last])
	}
	*open = (*open)[:last]
}

func (open waterOpen) reinsert(index int) {
	last := len(open) - 1
	saved := open[last]
	open[last] = open[index]
	open.moveDown(index, last, saved)
	open.moveUp(last, 0, open[last])
}

func (grid *waterGrid) cell(index uint32) waterCell {
	return waterCell{int(index % uint32(grid.width)), int(index / uint32(grid.width))}
}

func (grid *waterGrid) index(cell waterCell) (uint32, bool) {
	if uint(cell.x) >= uint(grid.width) || uint(cell.z) >= uint(grid.height) {
		return 0, false
	}
	return uint32(cell.z*grid.width + cell.x), true
}

func (cell waterCell) heading(next waterCell) uint8 {
	if cell.x == next.x {
		if next.z < cell.z {
			return 0
		}
		return 4
	}
	if next.x > cell.x {
		if next.z < cell.z {
			return 1
		}
		if next.z > cell.z {
			return 3
		}
		return 2
	}
	if next.z > cell.z {
		return 5
	}
	if next.z < cell.z {
		return 7
	}
	return 6
}

func waterDirectionBit(direction uint8) uint8 {
	return 1 << (direction & 7)
}

func (grid *waterGrid) waterNeighbors(cell waterCell, direction uint8, stop func(x, z int) bool) uint8 {
	forward := waterDirectionBit(direction)
	leftBit, rightBit := waterDirectionBit(direction-1), waterDirectionBit(direction+1)
	leftSide, rightSide := waterDirectionBit(direction-2), waterDirectionBit(direction+2)
	neighbors := forward
	if direction&1 != 0 {
		neighbors |= leftBit | rightBit
	}
	if stop != nil && stop(cell.x, cell.z) {
		return neighbors | leftBit | rightBit | leftSide | rightSide
	}

	span := uint8(1 + (direction & 1))
	if grid.walkableNeighbor(cell.x, cell.z, direction-span) &&
		!grid.walkableNeighbor(cell.x, cell.z, direction-span-1) {
		neighbors |= waterDirectionBit(direction - span)
	}
	if grid.walkableNeighbor(cell.x, cell.z, direction+span) &&
		!grid.walkableNeighbor(cell.x, cell.z, direction+span+1) {
		neighbors |= waterDirectionBit(direction + span)
	}

	restricted := grid.restricted[cell.z*grid.width+cell.x] != 0
	if grid.restrictedAt(cell.x+stepX[direction], cell.z+stepZ[direction]) != restricted {
		return neighbors | leftBit | rightBit | leftSide | rightSide
	}
	left, right := (direction-1)&7, (direction+1)&7
	if grid.restrictedAt(cell.x+stepX[left], cell.z+stepZ[left]) != restricted {
		neighbors |= leftBit | rightBit | leftSide
	}
	if grid.restrictedAt(cell.x+stepX[right], cell.z+stepZ[right]) != restricted {
		neighbors |= leftBit | rightBit | rightSide
	}
	return neighbors
}

func (grid *waterGrid) searchWaterPath(origin, destination waterCell, edgeCost waterEdgeCost,
	stop func(x, z int) bool, observeJump waterJumpObserver, observeHeap waterHeapObserver) []waterCell {
	start, valid := grid.index(origin)
	if !valid {
		return nil
	}
	goal, valid := grid.index(destination)
	if !valid {
		return nil
	}
	if start == goal {
		return []waterCell{origin}
	}

	clear(grid.openTiles)
	tryBlockedStart := grid.traversable[start] == 0
	open := make(waterOpen, 0, 256)
	closed := make([]bool, len(grid.traversable))
	nodes := make(map[uint32]waterNode, 256)
	nodes[start] = waterNode{parent: ^uint32(0)}
	initial := waterOpenNode{cell: start, priority: waterHeuristic(origin, destination)}
	if observeHeap != nil {
		observeHeap(1, initial, 0)
	}
	open.push(initial)
	for len(open) > 0 {
		current := open[0].cell
		if current == goal {
			path := []waterCell{destination}
			for parent := nodes[goal].parent; parent != ^uint32(0); parent = nodes[parent].parent {
				path = append(path, grid.cell(parent))
			}
			for left, right := 0, len(path)-1; left < right; left, right = left+1, right-1 {
				path[left], path[right] = path[right], path[left]
			}
			return path
		}
		if observeHeap != nil {
			observeHeap(2, open[0], 0)
		}
		open.pop()
		closed[current] = true
		node := nodes[current]
		mask := uint8(255)
		if current != start {
			cell := grid.cell(current)
			mask = grid.waterNeighbors(cell, grid.cell(node.parent).heading(cell), stop)
		}
		for direction := uint8(0); direction < 8; direction++ {
			if mask&waterDirectionBit(direction) == 0 {
				continue
			}
			index := grid.jump(goal, current, direction, tryBlockedStart, stop)
			if observeJump != nil {
				observeJump(current, direction, index)
			}
			if index < 0 || closed[index] {
				continue
			}
			next := uint32(index)
			old, seen := nodes[next]
			cost := float32(float64(node.cost) + edgeCost(current, next))
			if !seen {
				nodes[next] = waterNode{parent: current, cost: cost}
				priority := cost + waterHeuristic(grid.cell(next), destination)
				entry := waterOpenNode{cell: next, priority: priority}
				if observeHeap != nil {
					observeHeap(1, entry, 0)
				}
				open.push(entry)
			} else if cost < old.cost {
				for i, entry := range open {
					if entry.cell == next {
						if observeHeap != nil {
							observeHeap(3, entry, i)
						}
						// The engine applies the priority change to a temporary copy,
						// then reinserts the entry in the original queue.
						open.reinsert(i)
						nodes[next] = waterNode{parent: current, cost: cost}
						break
					}
				}
			}
		}
	}
	return nil
}

func waterHeuristic(current, destination waterCell) float32 {
	dx, dz := current.x-destination.x, current.z-destination.z
	if dx < 0 {
		dx = -dx
	}
	if dz < 0 {
		dz = -dz
	}
	return float32(max(dx, dz))
}

func (grid *waterGrid) defaultEdgeCost(from, to uint32, scale float64) float64 {
	a, b := grid.cell(from), grid.cell(to)
	dx, dz := a.x-b.x, a.z-b.z
	distance := math.Sqrt(float64(dx*dx + dz*dz))
	if grid.restricted[from] != 0 || grid.restricted[to] != 0 {
		return distance * scale
	}
	return distance
}
