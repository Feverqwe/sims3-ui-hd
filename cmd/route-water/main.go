package main

func nearWaterPoint(x, z int, pointX, pointZ int32) bool {
	dx, dz := int32(x)-pointX, int32(z)-pointZ
	return dx >= -3 && dx <= 3 && dz >= -3 && dz <= 3
}

func main() {}
