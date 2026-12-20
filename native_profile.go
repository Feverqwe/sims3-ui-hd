package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
)

//go:embed installer/native-profile.patch.gz
var nativeProfilePatch []byte

//go:embed installer/native-extras.patch.gz
var nativeExtrasPatch []byte

const (
	nativePatchMagic   = "S3HD\x00\x00\x00\x01"
	nativePatchHeadLen = 8 + 2*sha256.Size + 8
)

func applyNativeProfile(stock, delta []byte) ([]byte, error) {
	if executableHash(stock) != originalEXEHash {
		return nil, fmt.Errorf("expected the original Steam 1.67 TS3W.exe")
	}
	patch, err := gzip.NewReader(bytes.NewReader(delta))
	if err != nil {
		return nil, err
	}
	defer patch.Close()
	header := make([]byte, nativePatchHeadLen)
	if _, err := io.ReadFull(patch, header); err != nil {
		return nil, err
	}
	digest := sha256.Sum256(stock)
	if string(header[:8]) != nativePatchMagic || !bytes.Equal(header[8:40], digest[:]) {
		return nil, fmt.Errorf("the native profile patch targets a different executable")
	}
	order := binary.LittleEndian
	size, ranges := int(order.Uint32(header[72:])), int(order.Uint32(header[76:]))
	if size < len(stock) || size-len(stock) > 4<<20 || ranges > size {
		return nil, fmt.Errorf("invalid native profile patch size")
	}
	result := make([]byte, size)
	copy(result, stock)
	var rangeHeader [8]byte
	end := 0
	for range ranges {
		if _, err := io.ReadFull(patch, rangeHeader[:]); err != nil {
			return nil, err
		}
		start, length := int(order.Uint32(rangeHeader[:])), int(order.Uint32(rangeHeader[4:]))
		if start < end || length == 0 || start > len(result) || length > len(result)-start {
			return nil, fmt.Errorf("invalid native profile patch range")
		}
		end = start + length
		if _, err := io.ReadFull(patch, result[start:end]); err != nil {
			return nil, err
		}
	}
	digest = sha256.Sum256(result)
	if read, err := patch.Read(rangeHeader[:1]); read != 0 || err != io.EOF || !bytes.Equal(header[40:72], digest[:]) {
		return nil, fmt.Errorf("the native profile output failed verification")
	}
	return result, nil
}

type nativeOptions struct {
	ui, thumbnails, fix4k, offline, intro, fps, loading bool
	d3d9On12, uiScale150, routingQueue, performance     bool
	fixFullscreenGamma                                  bool
	hideManagedModEntry                                 bool
	routing                                             nativeRoutingOptions
}

type nativeRoutingOptions struct {
	waterRoute, focusedRouteFilters, nativeRouteLog, localRouteLoop, neighborReuse bool
	regionalRouteOptimizations                                                     bool
}

// These call sites select physical thumbnail dimensions and keep the original
// logical geometry. The CAS portrait draw hook belongs to the marked UI layouts.
var thumbnailNativeEdits = [...]struct{ address, size int }{
	{0xd5c89f, 5}, {0xd5e1ca, 5}, {0xd5c9bd, 5}, {0xd63db0, 5}, // Generation and archive upload.
	{0xd4b3cc, 10}, {0xd6348a, 3}, {0xd634c3, 3}, {0xd63524, 6}, // Scene surfaces and transfer crop.
	{0x446098, 6}, {0x4460c7, 5}, {0x77ff52, 5}, // Embedded world previews.
	{0x9dd22d, 24},                // Memory photos.
	{0xb38e2c, 10}, {0xb381ee, 6}, // Material previews.
}

func copyNativeEdit(target, source []byte, address, size int) {
	offset := address - imageBase
	copy(target[offset:offset+size], source[offset:offset+size])
}

func buildNativeOptions(stock []byte, enabled nativeOptions) ([]byte, error) {
	if executableHash(stock) != originalEXEHash {
		return nil, fmt.Errorf("expected the original Steam 1.67 TS3W.exe")
	}
	image := bytes.Clone(stock)
	var err error
	switch {
	case enabled.ui || enabled.thumbnails:
		image, err = applyNativeProfile(stock, nativeProfilePatch)
	case enabled.fps || enabled.loading:
		image, err = applyNativeProfile(stock, nativeExtrasPatch)
	}
	if err != nil {
		return nil, err
	}
	if enabled.thumbnails && !enabled.ui {
		// Keep the mapped code sections and start the stock code/data from the
		// original image. Activate only the requested hooks from the full patch.
		full := image
		image = bytes.Clone(full)
		pe := int(binary.LittleEndian.Uint32(stock[0x3c:]))
		headers := int(binary.LittleEndian.Uint32(stock[pe+24+60:]))
		copy(image[headers:len(stock)], stock[headers:])
		for _, edit := range thumbnailNativeEdits {
			copyNativeEdit(image, full, edit.address, edit.size)
		}
		if enabled.fps {
			copyNativeEdit(image, full, 0x611725, 5)
		}
		if enabled.loading {
			copyNativeEdit(image, full, 0xec8a2b, 5)
			copyNativeEdit(image, full, 0xec8e5d, 5)
			copyNativeEdit(image, full, 0xec85e9, 7)
			copyNativeEdit(image, full, 0xec8ab2, 5)
		}
	}
	if enabled.ui && !enabled.thumbnails {
		for _, edit := range thumbnailNativeEdits {
			copyNativeEdit(image, stock, edit.address, edit.size)
		}
	}
	restore := func(address, size int) {
		copyNativeEdit(image, stock, address, size)
	}
	if !enabled.fix4k && enabled.ui {
		for _, hook := range cleanupHooks {
			restore(hook.address, len(hook.original)/2)
		}
		restore(cleanupAddress, len(cleanupCode)/2)
	}
	if enabled.fix4k && !enabled.ui {
		if err := applyEAGimex(image); err != nil {
			return nil, err
		}
	}
	for _, option := range []struct {
		enabled bool
		edits   []startupEdit
	}{
		{enabled.offline, offlineEdits},
		{enabled.intro, introEdits},
	} {
		if option.enabled {
			applyStartupEdits(image, option.edits)
		} else {
			for _, edit := range option.edits {
				restore(edit.address, len(edit.before))
			}
		}
	}
	if !enabled.fps {
		restore(0x611725, 5)
	}
	if !enabled.loading {
		restore(0xec8a2b, 5)
		restore(0xec8e5d, 5)
		restore(0xec85e9, 7)
		restore(0xec8ab2, 5)
	}
	if enabled.ui {
		height := uint32(1440)
		if enabled.uiScale150 {
			height = 1080
			image, err = patchNativeUIGeometry150(image)
			if err != nil {
				return nil, err
			}
		}
		// At ×1.5 the geometry section occupies the slot used by the minimum
		// resolution hook at ×2. Place the fixed-address performance helpers first.
		if enabled.uiScale150 && enabled.performance && enabled.routing != (nativeRoutingOptions{}) {
			image, err = patchNativePerformance(image, enabled.routing)
			if err != nil {
				return nil, err
			}
		}
		image, err = patchMinimumResolution(image, height)
		if err != nil {
			return nil, err
		}
	}
	if enabled.performance && !enabled.uiScale150 && enabled.routing != (nativeRoutingOptions{}) {
		image, err = patchNativePerformance(image, enabled.routing)
		if err != nil {
			return nil, err
		}
	}
	if enabled.d3d9On12 {
		image, err = patchD3D9On12(image)
		if err != nil {
			return nil, err
		}
	}
	if enabled.fixFullscreenGamma {
		if err := patchFullscreenGamma(image); err != nil {
			return nil, err
		}
	}
	if enabled.routingQueue && !enabled.performance {
		image, err = patchRoutingQueue(image)
		if err != nil {
			return nil, err
		}
	}
	if enabled.fix4k {
		image, err = applyFeaturedPNGDownload(image)
		if err != nil {
			return nil, err
		}
	}
	if enabled.ui {
		scale := float32(2)
		if enabled.uiScale150 {
			scale = 1.5
		}
		image, err = patchComboPopupFrame(image, scale)
		if err != nil {
			return nil, err
		}
	}
	if enabled.performance && enabled.routing == (nativeRoutingOptions{}) {
		image, err = patchStableRouting(image)
		if err != nil {
			return nil, err
		}
	}
	if enabled.hideManagedModEntry {
		image, err = patchManagedModList(image)
		if err != nil {
			return nil, err
		}
	}
	if enabled.routing.regionalRouteOptimizations {
		image, err = patchRegionalPerformance(image)
		if err != nil {
			return nil, err
		}
	}
	if enabled.performance {
		image, err = patchCellPlacement(image)
		if err != nil {
			return nil, err
		}
		return patchCASSort(image)
	}
	return image, nil
}

func runBuildNativeProfile(args []string) error {
	flags := flag.NewFlagSet("build-native-profile", flag.ContinueOnError)
	input := flags.String("input", "", "original Steam 1.67 TS3W.exe")
	output := flags.String("output", "", "new executable for the selected components")
	ui := flags.Bool("ui", true, "scale the interface")
	scale := flags.String("ui-scale", "2", "interface scale (1.5 or 2)")
	thumbnails := flags.Bool("thumbnails", true, "double thumbnails")
	fix4k := flags.Bool("fix-4k", true, "fix PNG decoding leaks and reject incomplete Store thumbnails")
	d3d9On12 := flags.Bool("d3d9on12", false, "use the Windows Direct3D 9 on Direct3D 12 runtime")
	fullscreenGamma := flags.Bool("fix-fullscreen-gamma", false, "correct gamma in fullscreen captures")
	offline := flags.Bool("offline", true, "disable network sessions")
	intro := flags.Bool("skip-intro", true, "skip intro movies")
	fps := flags.Bool("frame-cap", true, "limit presentation to 120 FPS")
	loading := flags.Bool("random-loading", true, "randomize the startup theme and tips")
	routingQueue := flags.Bool("fix-routing-queue", false, "reduce simulation stalls during route searches")
	performance := flags.Bool("fix-performance", false, "apply the combined native performance fixes")
	routeRuntime := flags.Bool("route-runtime", false, "enable the full routing profile with its companion library")
	waterRoute := flags.Bool("water-route", false, "enable the companion x86 Go water route library")
	focusedRouteFilters := flags.Bool("test-route-filters", false, "enable the x86 candidate filters for standalone testing")
	nativeRouteLog := flags.Bool("log-native-routes", false, "record stock planner requests with the diagnostic x86 DLL")
	localRouteLoop := flags.Bool("local-route-loop", false, "enable the companion x86 local route loop during regional candidate retries")
	neighborReuse := flags.Bool("route-neighbor-reuse", false, "reuse local routing neighbors within a request")
	regionalRouteOptimizations := flags.Bool("regional-route-optimizations", false, "enable the companion x86 regional routing libraries and saved exit fixes")
	flags.BoolVar(localRouteLoop, "test-local-route-loop", false, "alias for -local-route-loop")
	hideManagedModEntry := flags.Bool("hide-managed-mod-entry", false, "omit the Setup managed package from the startup mod list")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" || *output == "" || flags.NArg() != 0 {
		return fmt.Errorf("build-native-profile requires -input and -output")
	}
	if *scale != "2" && *scale != "1.5" {
		return fmt.Errorf("unsupported interface scale %q", *scale)
	}
	if *scale == "1.5" && !*ui {
		return fmt.Errorf("interface scale 1.5 requires the interface component")
	}
	if *routeRuntime {
		if !*performance || *nativeRouteLog || *focusedRouteFilters {
			return fmt.Errorf("-route-runtime requires -fix-performance and the standard routing profile")
		}
		*waterRoute, *localRouteLoop, *neighborReuse, *regionalRouteOptimizations = true, true, true, true
	}
	if *waterRoute && !*performance {
		return fmt.Errorf("-water-route requires -fix-performance")
	}
	if *nativeRouteLog && !*performance {
		return fmt.Errorf("-log-native-routes requires -fix-performance")
	}
	if *localRouteLoop && !*performance {
		return fmt.Errorf("-local-route-loop requires -fix-performance")
	}
	if *focusedRouteFilters && !*performance {
		return fmt.Errorf("-test-route-filters requires -fix-performance")
	}
	if *neighborReuse && (!*performance || !*waterRoute || !*localRouteLoop || *nativeRouteLog || *focusedRouteFilters) {
		return fmt.Errorf("-route-neighbor-reuse requires the standard optimized routing profile")
	}
	if *regionalRouteOptimizations && (!*performance || !*waterRoute || !*localRouteLoop || *nativeRouteLog || *focusedRouteFilters) {
		return fmt.Errorf("-regional-route-optimizations requires the standard optimized routing profile")
	}
	stock, err := os.ReadFile(*input)
	if err != nil {
		return err
	}
	thumbnailsSet := false
	flags.Visit(func(value *flag.Flag) { thumbnailsSet = thumbnailsSet || value.Name == "thumbnails" })
	if !thumbnailsSet {
		*thumbnails = *ui
	}
	image, err := buildNativeOptions(stock, nativeOptions{
		ui: *ui, thumbnails: *thumbnails, fix4k: *fix4k, offline: *offline,
		intro: *intro, fps: *fps, loading: *loading,
		d3d9On12: *d3d9On12, uiScale150: *scale == "1.5", routingQueue: *routingQueue, performance: *performance,
		fixFullscreenGamma:  *fullscreenGamma,
		hideManagedModEntry: *hideManagedModEntry,
		routing: nativeRoutingOptions{
			waterRoute: *waterRoute, focusedRouteFilters: *focusedRouteFilters,
			nativeRouteLog: *nativeRouteLog, localRouteLoop: *localRouteLoop, neighborReuse: *neighborReuse,
			regionalRouteOptimizations: *regionalRouteOptimizations,
		},
	})
	if err != nil {
		return err
	}
	return writeNewFile(*output, image)
}
