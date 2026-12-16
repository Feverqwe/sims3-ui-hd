//go:build windows && 386 && cgo && routewaterlocal && routewaterneighbororder

package main

// #cgo CFLAGS: -DSIMS3UIHD_LOCAL_NEIGHBOR_ORDER
import "C"
