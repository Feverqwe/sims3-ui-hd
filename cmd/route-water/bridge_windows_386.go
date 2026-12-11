package main

/*
#include <stdint.h>
double WaterPathStockCost(int width, int height, uint32_t from, uint32_t to,
                          uint8_t **restrictions, float scale, void *context);
void WaterPathPublish(void *result, const uint32_t *points, int count);
*/
import "C"

import "unsafe"

//export StandWaterReady
func StandWaterReady() C.uint32_t {
	initWaterDiagnostics()
	return 1
}

//export GoRouteWaterPath
func GoRouteWaterPath(cells *C.uint8_t, restrictions **C.uint8_t, width, height C.int, scale C.float,
	start, goal *C.uint32_t, result, context unsafe.Pointer) C.uint8_t {
	size := int(width) * int(height)
	grid := waterGrid{
		width:       int(width),
		height:      int(height),
		traversable: unsafe.Slice((*byte)(cells), size),
		restricted:  unsafe.Slice((*byte)(*restrictions), size),
		// The stop predicate reads only the captured endpoints. Native edge
		// costs are evaluated between jumps, outside any open span.
		staticJumpMasks: true,
	}
	grid.setDirections()
	var stop func(int, int) bool
	if context != nil {
		ends := *(*[4]int32)(unsafe.Add(context, 0x10))
		windows := newWaterStopWindows(grid.width, grid.height, ends)
		grid.stopWindows = &windows
		stop = func(x, z int) bool {
			return nearWaterPoint(x, z, ends[0], ends[1]) || nearWaterPoint(x, z, ends[2], ends[3])
		}
	}
	edgeCost := func(from, to uint32) float64 {
		if stop != nil {
			a, b := grid.cell(from), grid.cell(to)
			if stop(a.x, a.z) && stop(b.x, b.z) {
				cost := float64(C.WaterPathStockCost(width, height, C.uint32_t(from), C.uint32_t(to), restrictions, scale, context))
				// Native callbacks can update the view of a cell before the next jump.
				clear(grid.openTiles)
				return cost
			}
		}
		return grid.defaultEdgeCost(from, to, float64(scale))
	}
	begin, end := *(*[2]uint32)(unsafe.Pointer(start)), *(*[2]uint32)(unsafe.Pointer(goal))
	path := grid.searchWaterPath(waterCell{int(begin[0]), int(begin[1])}, waterCell{int(end[0]), int(end[1])},
		edgeCost, stop, nil, nil)
	if len(path) == 0 {
		C.WaterPathPublish(result, nil, 0)
		return 0
	}
	// A Go int on the Windows 386 target occupies one word in the native XY pair.
	C.WaterPathPublish(result, (*C.uint32_t)(unsafe.Pointer(&path[0])), C.int(len(path)))
	return 1
}
