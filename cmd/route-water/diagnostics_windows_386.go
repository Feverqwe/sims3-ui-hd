//go:build routewaterdebug

package main

/*
#cgo CFLAGS: -DSIMS3UIHD_WATER_DEBUG
#include "route_diagnostics.h"
#include <stdint.h>
uint32_t WaterDebugModulePath(uint16_t *path, uint32_t capacity);
void WaterDebugConfigure(int mode);
*/
import "C"

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type routeDiagnosticSummary struct {
	Kind            string      `json:"kind"`
	Status          int32       `json:"status"`
	Segments        *int32      `json:"segments,omitempty"`
	ManagerUS       *float64    `json:"manager_us,omitempty"`
	LocalUS         *float64    `json:"local_us,omitempty"`
	RegionUS        *float64    `json:"region_us,omitempty"`
	WaterUS         *float64    `json:"water_us,omitempty"`
	FilterUS        *float64    `json:"filter_us,omitempty"`
	ManagerCalls    uint32      `json:"manager_calls"`
	ManagerStatus   *int32      `json:"manager_status,omitempty"`
	Primary         uint32      `json:"primary_passes"`
	Fallback        uint32      `json:"fallback_passes"`
	PrimaryFailure  *int32      `json:"primary_failure,omitempty"`
	Local           *uint32     `json:"local_searches,omitempty"`
	Region          *uint32     `json:"region_searches,omitempty"`
	Water           *uint32     `json:"water_searches,omitempty"`
	Filter          uint32      `json:"go_filter_calls"`
	NativeOrigin    *[3]float32 `json:"origin_xyz,omitempty"`
	FollowerID      string      `json:"follower_id,omitempty"`
	PrimaryTarget   *[2]float32 `json:"primary_target_xz,omitempty"`
	PrimaryFlags    *uint32     `json:"primary_flags,omitempty"`
	LotTransitions  *uint32     `json:"lot_transition_searches,omitempty"`
	LotTransitionUS *float64    `json:"lot_transition_us,omitempty"`
}

type waterDiagnostic struct {
	*routeDiagnosticSummary
	RouteID   uint32 `json:"route_id,omitempty"`
	flushed   chan struct{}
	Event     string                    `json:"event"`
	Time      time.Time                 `json:"utc"`
	PID       int                       `json:"pid"`
	ThreadID  uint32                    `json:"tid,omitempty"`
	Engine    string                    `json:"engine"`
	QPCStart  int64                     `json:"qpc_start,omitempty"`
	QPCEnd    int64                     `json:"qpc_end,omitempty"`
	QPCFreq   int64                     `json:"qpc_frequency,omitempty"`
	Sequence  uint32                    `json:"sequence,omitempty"`
	Width     int                       `json:"width,omitempty"`
	Height    int                       `json:"height,omitempty"`
	Start     *[2]uint32                `json:"start,omitempty"`
	Goal      *[2]uint32                `json:"goal,omitempty"`
	Endpoints *waterDiagnosticEndpoints `json:"endpoints,omitempty"`
	StartNode *uint32                   `json:"start_node,omitempty"`
	GoalNode  *uint32                   `json:"goal_node,omitempty"`
	Scale     *float32                  `json:"scale,omitempty"`
	Found     *bool                     `json:"found,omitempty"`
	Points    *int                      `json:"points,omitempty"`
	ElapsedUS *float64                  `json:"elapsed_us,omitempty"`
	Dropped   uint32                    `json:"dropped,omitempty"`
}

type waterDiagnosticEndpoints struct {
	StartWalkable   bool `json:"start_walkable"`
	GoalWalkable    bool `json:"goal_walkable"`
	StartRestricted bool `json:"start_restricted"`
	GoalRestricted  bool `json:"goal_restricted"`
}

var waterDiagnosticOnce sync.Once
var waterDiagnosticQueue atomic.Value
var waterDiagnosticSequence atomic.Uint32
var waterDiagnosticDropped atomic.Uint32

func initWaterDiagnostics() {
	waterDiagnosticOnce.Do(func() {
		var path [32768]uint16
		length := int(C.WaterDebugModulePath((*C.uint16_t)(&path[0]), C.uint32_t(len(path))))
		if length == 0 || length >= len(path) {
			return
		}
		module := syscall.UTF16ToString(path[:length])
		if !filepath.IsAbs(module) {
			return
		}
		file, err := os.OpenFile(filepath.Join(filepath.Dir(module), "route.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return
		}
		engine := "go"
		forceStock := 0
		if base := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(base) {
			mode, _ := os.ReadFile(filepath.Join(base, "Sims3UIHD", "route-water-mode.txt"))
			if strings.EqualFold(strings.TrimSpace(string(mode)), "stock") {
				engine, forceStock = "stock", 1
			}
		}
		encoder := json.NewEncoder(file)
		if err := encoder.Encode(waterDiagnostic{Event: "session", Time: time.Now().UTC(), PID: os.Getpid(), Engine: engine}); err != nil {
			_ = file.Close()
			return
		}
		queue := make(chan waterDiagnostic, 256)
		waterDiagnosticQueue.Store(queue)
		go func() {
			for record := range queue {
				if record.flushed != nil {
					close(record.flushed)
					continue
				}
				record.Dropped = waterDiagnosticDropped.Swap(0)
				if err := encoder.Encode(record); err != nil {
					_ = file.Close()
					return
				}
			}
		}()
		C.WaterDebugConfigure(C.int(forceStock))
	})
}

//export WaterDebugRecord
func WaterDebugRecord(routeID, threadID C.uint32_t, mode, width, height C.int, begin, end *C.uint32_t,
	endpointMask C.int, scale C.float, found C.uint8_t, points C.int, started, ticks, frequency C.int64_t) {
	queue, _ := waterDiagnosticQueue.Load().(chan waterDiagnostic)
	if queue == nil || frequency <= 0 {
		return
	}
	engine := "go"
	switch mode {
	case 1:
		engine = "stock"
	case 2:
		engine = "stock_fallback"
	}
	elapsed := float64(ticks) * 1e6 / float64(frequency)
	ok, count := found != 0, int(points)
	record := waterDiagnostic{Event: "water_search", RouteID: uint32(routeID), Time: time.Now().UTC(), PID: os.Getpid(),
		ThreadID: uint32(threadID), QPCStart: int64(started), QPCEnd: int64(started + ticks), QPCFreq: int64(frequency),
		Engine: engine, Sequence: waterDiagnosticSequence.Add(1), Width: int(width), Height: int(height),
		Found: &ok, Points: &count, ElapsedUS: &elapsed}
	// Only inspect coordinates from inputs that passed the native guard.
	if mode != 2 {
		start := [2]uint32{uint32(*begin), uint32(*(*C.uint32_t)(unsafe.Add(unsafe.Pointer(begin), 4)))}
		goal := [2]uint32{uint32(*end), uint32(*(*C.uint32_t)(unsafe.Add(unsafe.Pointer(end), 4)))}
		value := float32(scale)
		record.Start, record.Goal, record.Scale = &start, &goal, &value
		record.Endpoints = &waterDiagnosticEndpoints{
			StartWalkable: endpointMask&1 != 0, GoalWalkable: endpointMask&2 != 0,
			StartRestricted: endpointMask&4 != 0, GoalRestricted: endpointMask&8 != 0,
		}
	}
	submitRouteDiagnostic(queue, record)
}

func startWorldDiagnostics() time.Time {
	if waterDiagnosticQueue.Load() == nil {
		return time.Time{}
	}
	return time.Now()
}

func recordWorldDiagnostics(started time.Time, start, goal uint32, points int) {
	if started.IsZero() {
		return
	}
	queue, _ := waterDiagnosticQueue.Load().(chan waterDiagnostic)
	elapsed := float64(time.Since(started)) / float64(time.Microsecond)
	found := points > 0
	submitRouteDiagnostic(queue, waterDiagnostic{
		Event: "world_search", RouteID: uint32(C.RouteDiagnosticID()), Time: time.Now().UTC(), PID: os.Getpid(), Engine: "go",
		Sequence: waterDiagnosticSequence.Add(1), Found: &found, Points: &points, ElapsedUS: &elapsed,
		StartNode: &start, GoalNode: &goal,
	})
}

func submitRouteDiagnostic(queue chan waterDiagnostic, record waterDiagnostic) {
	select {
	case queue <- record:
	default:
		waterDiagnosticDropped.Add(1)
	}
}

//export RouteDiagnosticRecord
func RouteDiagnosticRecord(id, kind C.uint32_t, status, segments C.int32_t, ticks, managerTicks, frequency C.int64_t,
	managers C.uint32_t, managerStatus C.int32_t, primary, fallback C.uint32_t, primaryFailure C.int32_t,
	local, region, water, filter C.uint32_t, localTicks, regionTicks, waterTicks, filterTicks C.int64_t,
	native *C.route_native_metadata) {
	queue, _ := waterDiagnosticQueue.Load().(chan waterDiagnostic)
	if queue == nil || frequency <= 0 {
		return
	}
	var name string
	switch kind {
	case C.ROUTE_EXPLICIT:
		name = "explicit_point"
	case C.ROUTE_IMPLICIT:
		name = "implicit_point"
	case C.ROUTE_MANAGER:
		name = "manager"
	default:
		return
	}
	summary := &routeDiagnosticSummary{
		Kind: name, Status: int32(status), ManagerCalls: uint32(managers),
		Primary: uint32(primary), Fallback: uint32(fallback),
		Filter: uint32(filter),
	}
	summary.LocalUS = diagnosticDuration(localTicks, frequency)
	summary.RegionUS = diagnosticDuration(regionTicks, frequency)
	summary.WaterUS = diagnosticDuration(waterTicks, frequency)
	summary.FilterUS = diagnosticDuration(filterTicks, frequency)
	if segments >= 0 {
		count := int32(segments)
		summary.Segments = &count
	}
	if managers > 0 {
		duration := float64(managerTicks) * 1e6 / float64(frequency)
		result := int32(managerStatus)
		summary.ManagerUS, summary.ManagerStatus = &duration, &result
	}
	if primaryFailure != -1<<31 {
		code := int32(primaryFailure)
		summary.PrimaryFailure = &code
	}
	engine := "go"
	if native.active != 0 {
		engine = "stock"
		transitions := uint32(native.lot_transitions)
		summary.LotTransitions = &transitions
		summary.LotTransitionUS = diagnosticDuration(native.lot_transition_ticks, frequency)
		if follower := uint64(native.follower_high)<<32 | uint64(native.follower_low); follower != 0 {
			summary.FollowerID = strconv.FormatUint(follower, 16)
		}
		if native.has_origin != 0 {
			origin := [3]float32{float32(native.origin[0]), float32(native.origin[1]), float32(native.origin[2])}
			if finiteRouteCoordinates(origin[:]) {
				summary.NativeOrigin = &origin
			}
		}
		if native.has_primary != 0 {
			flags := uint32(native.primary_flags)
			summary.PrimaryFlags = &flags
			target := [2]float32{float32(native.primary_target[0]), float32(native.primary_target[1])}
			if finiteRouteCoordinates(target[:]) {
				summary.PrimaryTarget = &target
			}
		}
	} else {
		localCount, regionCount, waterCount := uint32(local), uint32(region), uint32(water)
		summary.Local, summary.Region, summary.Water = &localCount, &regionCount, &waterCount
	}
	elapsed := float64(ticks) * 1e6 / float64(frequency)
	submitRouteDiagnostic(queue, waterDiagnostic{
		Event: "route", Time: time.Now().UTC(), PID: os.Getpid(), Engine: engine,
		RouteID: uint32(id), ElapsedUS: &elapsed, routeDiagnosticSummary: summary,
	})
}

func finiteRouteCoordinates(values []float32) bool {
	for _, value := range values {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return false
		}
	}
	return true
}

func diagnosticDuration(ticks, frequency C.int64_t) *float64 {
	if ticks <= 0 {
		return nil
	}
	elapsed := float64(ticks) * 1e6 / float64(frequency)
	return &elapsed
}

//export RouteDebugFlush
func RouteDebugFlush() C.int {
	queue, _ := waterDiagnosticQueue.Load().(chan waterDiagnostic)
	if queue == nil {
		return 0
	}
	done := make(chan struct{})
	timeout := time.NewTimer(2 * time.Second)
	defer timeout.Stop()
	select {
	case queue <- waterDiagnostic{flushed: done}:
	case <-timeout.C:
		return 0
	}
	select {
	case <-done:
		return 1
	case <-timeout.C:
		return 0
	}
}

func recordPrimaryRoutePass() { C.RouteDiagnosticPhase(C.ROUTE_PRIMARY, 0) }

func recordRoutePrimaryFailure(status uint32) {
	C.RouteDiagnosticPhase(C.ROUTE_PRIMARY_FAILURE, C.int32_t(status))
}

func recordFallbackRoutePass() { C.RouteDiagnosticPhase(C.ROUTE_FALLBACK, 0) }
