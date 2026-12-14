package setup

import (
	_ "embed"
	"fmt"
)

const waterRouteName = "Sims3UIHDRoute.dll"
const waterRoutePath = "Game/Bin/" + waterRouteName
const legacyWaterRoutePath = "Game/Bin/Sims3UIHDRouteWater.dll"

const routeAdmissionName = "Sims3UIHDAdmission.dll"
const routeGatherName = "Sims3UIHDRouteGatherNative.dll"

//go:embed routeassets/Sims3UIHDAdmission.dll.bin
var routeAdmissionDLL []byte

//go:embed routeassets/Sims3UIHDRouteGatherNative.dll.bin
var routeGatherDLL []byte

type regionalRouteArtifacts struct {
	Admission artifact `json:"admission"`
	Gather    artifact `json:"gather"`
}

func planRoutingLibraries(game, build string, old, next manifest) ([]transfer, error) {
	changes, err := planRouteLibrary(game, build, waterRoutePath, legacyWaterRoutePath, old.WaterRoute, next.WaterRoute)
	if err != nil {
		return nil, err
	}
	var oldAdmission, oldGather, nextAdmission, nextGather *artifact
	if old.RegionalRoute != nil {
		oldAdmission, oldGather = &old.RegionalRoute.Admission, &old.RegionalRoute.Gather
	}
	if next.RegionalRoute != nil {
		nextAdmission, nextGather = &next.RegionalRoute.Admission, &next.RegionalRoute.Gather
	}
	for _, library := range [...]struct {
		name      string
		old, next *artifact
	}{
		{routeAdmissionName, oldAdmission, nextAdmission},
		{routeGatherName, oldGather, nextGather},
	} {
		transfers, err := planRouteLibrary(game, build, "Game/Bin/"+library.name, "", library.old, library.next)
		if err != nil {
			return nil, err
		}
		changes = append(changes, transfers...)
	}
	return changes, nil
}

func planRouteLibrary(game, build, relativePath, legacyPath string, old, next *artifact) ([]transfer, error) {
	if old == nil && next == nil {
		return nil, nil
	}
	for _, row := range []*artifact{old, next} {
		if row != nil && (!validHash(row.SHA) || row.Original != "") {
			return nil, fmt.Errorf("invalid routing library record")
		}
	}
	target, err := within(game, relativePath)
	if err != nil {
		return nil, err
	}
	sum, err := optionalChecksum(target)
	if err != nil {
		return nil, err
	}
	if sum != "" && (old == nil || sum != old.SHA) {
		return nil, fmt.Errorf("%s differs from the routing library managed by Setup", target)
	}
	var changes []transfer
	if sum == "" && old != nil && legacyPath != "" {
		legacy, err := within(game, legacyPath)
		if err != nil {
			return nil, err
		}
		legacySum, err := optionalChecksum(legacy)
		if err != nil {
			return nil, err
		}
		if legacySum != "" {
			if legacySum != old.SHA {
				return nil, fmt.Errorf("%s differs from the routing library managed by Setup", legacy)
			}
			changes = append(changes, transfer{target: legacy, expected: legacySum})
		}
	}
	if next == nil {
		if sum != "" {
			changes = append(changes, transfer{target: target, expected: sum})
		}
		return changes, nil
	}
	if next.SHA != sum {
		source, err := within(build, next.Source)
		if err != nil {
			return nil, err
		}
		changes = append(changes, transfer{target: target, source: source, expected: sum, sha: next.SHA})
	}
	return changes, nil
}
