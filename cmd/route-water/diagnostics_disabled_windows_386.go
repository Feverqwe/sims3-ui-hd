//go:build !routewaterdebug

package main

import "time"

func initWaterDiagnostics() {}

func startWorldDiagnostics() time.Time { return time.Time{} }

func recordWorldDiagnostics(time.Time, uint32, uint32, int) {}

func recordPrimaryRoutePass() {}

func recordRoutePrimaryFailure(uint32) {}

func recordFallbackRoutePass() {}
