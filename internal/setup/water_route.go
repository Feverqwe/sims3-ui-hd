package setup

import "fmt"

const waterRouteName = "Sims3UIHDRoute.dll"
const waterRoutePath = "Game/Bin/" + waterRouteName
const legacyWaterRoutePath = "Game/Bin/Sims3UIHDRouteWater.dll"

func planWaterRoute(game, build string, old, next *artifact) ([]transfer, error) {
	if old == nil && next == nil {
		return nil, nil
	}
	for _, row := range []*artifact{old, next} {
		if row != nil && (!validHash(row.SHA) || row.Original != "") {
			return nil, fmt.Errorf("invalid routing library record")
		}
	}
	target, err := within(game, waterRoutePath)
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
	if sum == "" && old != nil {
		legacy, err := within(game, legacyWaterRoutePath)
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
