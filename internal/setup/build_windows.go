package setup

import (
	"bytes"
	"compress/gzip"
	"context"
	"debug/pe"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func unpackBuildInputs(inputs fs.FS, stage string) error {
	return fs.WalkDir(inputs, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		destination := filepath.Join(stage, filepath.FromSlash(name))
		if entry.IsDir() {
			return os.MkdirAll(destination, 0755)
		}
		if !strings.HasSuffix(name, ".json.gz") && !strings.HasSuffix(name, ".py") {
			return nil
		}
		content, err := fs.ReadFile(inputs, name)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, content, 0644)
	})
}

func buildDLC(ctx context.Context, game, cache, basePath, output string, inputs fs.FS, report func(event)) error {
	return buildDLCWithStock(ctx, game, cache, basePath, output, filepath.Join(game, filepath.FromSlash(gameEXE)), "", defaultComponents, inputs, report)
}

func buildDLCWithStock(ctx context.Context, game, cache, basePath, output, stock, originals string, selected components, inputs fs.FS, report func(event)) error {
	game, cache, output, err := buildPaths(game, cache, output)
	if err != nil {
		return err
	}
	basePath, err = filepath.Abs(basePath)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(basePath)
	if err != nil {
		return err
	}
	var base manifest
	if err := json.Unmarshal(data, &base); err != nil {
		return err
	}
	if !filepath.IsAbs(base.Exe.Source) || !validHash(base.Exe.SHA) {
		return errors.New("the base build must supply a verified absolute executable path")
	}
	digest, err := checksum(base.Exe.Source)
	if err != nil {
		return err
	}
	if digest != base.Exe.SHA {
		return errors.New("the base executable differs from its build manifest")
	}

	if err := os.Mkdir(output, 0755); err != nil {
		return fmt.Errorf("creating a new DLC staging folder: %w", err)
	}
	archives := filepath.Join(output, "archives")
	options := []string{"-base-manifest", basePath, "-stock-exe", stock,
		"-ui=" + strconv.FormatBool(selected.UI), "-thumbnails=" + strconv.FormatBool(selected.Thumbnails)}
	if originals != "" {
		options = append(options, "-originals", originals)
	}
	report(event{Type: "step", Text: "Building the textures for installed add-ons"})
	cached, err := buildCachedImages(ctx, game, cache, "thumbnails", archives, "build-dlc-archives", options)
	if err != nil {
		return err
	}
	if !cached {
		if err := runImageBuilder(ctx, inputs, game, cache, "thumbnails", archives, report, "build_dlc_thumbnail_archives.py",
			"Generating uncached add-on textures", func(_ string) []string { return pythonFlags(options) }); err != nil {
			return fmt.Errorf("building the add-on archives: %w", err)
		}
	}

	report(event{Type: "step", Text: "Applying the add-on texture sizes to the staged executable"})
	return buildExecutable(ctx, "patch-grouped-density", "-input", base.Exe.Source,
		"-ui-roles", filepath.Join(archives, "ui-roles.json"), "-output", filepath.Join(output, "TS3W.exe"))
}

func buildPaths(game, cache, output string) (string, string, string, error) {
	game, err := resolvedDirectory(game, false)
	if err != nil {
		return "", "", "", err
	}
	cache, err = resolvedDirectory(cache, true)
	if err != nil {
		return "", "", "", err
	}
	output, err = resolvedDirectory(output, true)
	if err != nil {
		return "", "", "", err
	}
	for _, directory := range []string{cache, output} {
		if relative, err := filepath.Rel(game, directory); err == nil && filepath.IsLocal(relative) {
			return "", "", "", errors.New("the cache and build must be outside the Steam game folder")
		}
	}
	return game, cache, output, nil
}

func buildCachedImages(ctx context.Context, game, cache, cacheFolder, output, command string, options []string) (bool, error) {
	imageCache := cache
	if cacheFolder != "" {
		dir, err := within(cache, cacheFolder)
		if err != nil {
			return false, err
		}
		imageCache = dir
	}
	if err := os.MkdirAll(imageCache, 0755); err != nil {
		return false, err
	}
	args := []string{command, "-game", game, "-cache", imageCache, "-output", output}
	err := buildExecutable(ctx, append(args, options...)...)
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != TextureCacheMissExit {
		return false, err
	}
	return false, os.RemoveAll(output)
}

func buildImageProfile(ctx context.Context, inputs fs.FS, game, cache, cacheFolder, output string, report func(event),
	script, profile, label string, extra ...string) error {
	stage, err := os.MkdirTemp("", "sims3uihd-profile-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	content, err := fs.ReadFile(inputs, "installer/"+profile)
	if err != nil {
		return err
	}
	name := filepath.Join(stage, profile)
	if err := os.WriteFile(name, content, 0644); err != nil {
		return err
	}
	command := "build-cached-textures"
	options := append([]string{"-profile", name}, extra...)
	switch script {
	case "build_base_thumbnail_profile.py":
		command = "build-base-thumbnails"
	case "build_atlas_texture_profile.py":
		options = append(options, "-atlas")
	case "build_special_texture_profile.py":
		options = append(options, "-special")
	}
	report(event{Type: "step", Text: label})
	cached, err := buildCachedImages(ctx, game, cache, cacheFolder, output, command, options)
	if err != nil || cached {
		return err
	}
	if script == "build_special_texture_profile.py" {
		return buildSpecialTextures(ctx, inputs, game, cache, output, report)
	}
	return runImageBuilder(ctx, inputs, game, cache, cacheFolder, output, report, script,
		"Generating uncached textures", func(_ string) []string { return pythonFlags(append([]string{"-profile", name}, extra...)) })
}

func pythonFlags(options []string) []string {
	args := slices.Clone(options)
	for i, arg := range args {
		if strings.HasPrefix(arg, "-") {
			args[i] = "-" + arg
		}
	}
	return args
}

func runImageBuilder(ctx context.Context, inputs fs.FS, game, cache, cacheFolder, output string, report func(event),
	script, label string, options func(string) []string) error {
	model, err := prepareModel(ctx, cache, report)
	if err != nil {
		return err
	}
	imageCache, err := within(cache, cacheFolder)
	if err != nil {
		return err
	}
	report(event{Type: "step", Text: label})
	return runPackagedPython(ctx, inputs, cache, script, report, func(stage string) ([]string, error) {
		args := []string{"--game", game, "--cache", imageCache, "--weights", model, "--output", output}
		return append(args, options(stage)...), nil
	})
}

func runPackagedPython(ctx context.Context, inputs fs.FS, cache, script string, report func(event),
	options func(string) ([]string, error)) error {
	stage, err := os.MkdirTemp("", "sims3uihd-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := unpackBuildInputs(inputs, stage); err != nil {
		return err
	}
	python, err := inferenceTools(ctx, cache, report)
	if err != nil {
		return err
	}
	params, err := options(stage)
	if err != nil {
		return err
	}
	const invokeScript = "import runpy,sys; root=sys.argv.pop(1); path=sys.argv.pop(1); sys.path[:0]=[root,path]; sys.argv.pop(0); runpy.run_path(sys.argv[0], run_name='__main__')"
	args := []string{"-c", invokeScript, filepath.Join(stage, "preview"), filepath.Join(stage, "ui-hd"),
		filepath.Join(stage, "preview", script)}
	return runPython(ctx, python, "", append(args, params...)...)
}

func buildSpecialTextures(ctx context.Context, inputs fs.FS, game, cache, output string, report func(event)) error {
	model, err := prepareModel(ctx, cache, report)
	if err != nil {
		return err
	}
	report(event{Type: "step", Text: "Building the specialized frames and textures"})
	return runPackagedPython(ctx, inputs, cache, "build_special_texture_profile.py", report, func(stage string) ([]string, error) {
		data, err := fs.ReadFile(inputs, "installer/special-texture-profile.zip")
		if err != nil {
			return nil, err
		}
		path := filepath.Join(stage, "special-texture-profile.zip")
		if err := os.WriteFile(path, data, 0644); err != nil {
			return nil, err
		}
		return []string{"--game", game, "--output", output, "--profile", path, "--cache", cache, "--weights", model}, nil
	})
}

func buildExecutable(ctx context.Context, args ...string) error {
	backend, err := os.Executable()
	if err != nil {
		return err
	}
	return runHidden(ctx, backend, args...)
}

func buildSetupExecutable(ctx context.Context, stock, output string, selected components, waterRoute bool) error {
	args := []string{"build-native-profile", "-input", stock, "-output", output,
		"-hide-managed-mod-entry=" + strconv.FormatBool(selected.UI || selected.NoStore),
		"-water-route=" + strconv.FormatBool(waterRoute),
		"-local-route-loop=" + strconv.FormatBool(waterRoute),
		"-regional-route-optimizations=" + strconv.FormatBool(waterRoute),
		"-route-neighbor-reuse=" + strconv.FormatBool(waterRoute)}
	return buildExecutable(ctx, append(args, selected.nativeArgs()...)...)
}

func readPackagedWaterRoute() ([]byte, error) {
	backend, err := os.Executable()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(backend), waterRouteName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	dll, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("reading the packaged water route library: %w", err)
	}
	defer dll.Close()
	if dll.Machine != pe.IMAGE_FILE_MACHINE_I386 || dll.Characteristics&pe.IMAGE_FILE_DLL == 0 {
		return nil, errors.New("the packaged water route library must be a Windows x86 DLL")
	}
	return data, nil
}

func buildManaged(ctx context.Context, game, cache, output string, _ fs.FS, report func(event)) error {
	game, cache, output, err := buildPaths(game, cache, output)
	if err != nil {
		return err
	}
	if err := os.Mkdir(output, 0755); err != nil {
		return err
	}
	_, err = buildManagedProfile(ctx, game, output, report)
	return err
}

func checkOriginalBaseArchives(ctx context.Context, game, originals string, inputs fs.FS) error {
	var sources map[string]string
	if originals != "" {
		data, err := os.ReadFile(originals)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &sources); err != nil {
			return err
		}
	}
	profile, err := inputs.Open("installer/base-thumbnail-profile.json.gz")
	if err != nil {
		return err
	}
	defer profile.Close()
	reader, err := gzip.NewReader(profile)
	if err != nil {
		return err
	}
	defer reader.Close()
	var pinned struct {
		Context  []string          `json:"context"`
		Archives map[string]string `json:"archives"`
	}
	if err := json.NewDecoder(reader).Decode(&pinned); err != nil {
		return err
	}
	slices.Sort(pinned.Context)
	for _, name := range pinned.Context {
		if err := ctx.Err(); err != nil {
			return err
		}
		expected := pinned.Archives[name]
		if !validHash(expected) {
			return fmt.Errorf("invalid stock checksum for %s in the thumbnail profile", name)
		}
		path, err := within(game, name)
		if err != nil {
			return err
		}
		if source := sources[name]; source != "" {
			path = source
		}
		observed, err := optionalChecksum(path)
		if err != nil {
			return fmt.Errorf("reading the Steam archive %s: %w", name, err)
		}
		if observed != expected {
			return fmt.Errorf("%s is missing or differs from the original Steam archive. Verify the game files in Steam", name)
		}
	}
	return nil
}

func buildBaseComponents(ctx context.Context, game, cache, output string, inputs fs.FS, report func(event)) error {
	return buildBaseWithOptions(ctx, game, cache, output, filepath.Join(game, filepath.FromSlash(gameEXE)), "", inputs, defaultComponents, false, report)
}

func buildBaseWithOptions(ctx context.Context, game, cache, output, stock, originals string, inputs fs.FS, selected components, waterRoute bool, report func(event)) error {
	game, cache, output, err := buildPaths(game, cache, output)
	if err != nil {
		return err
	}
	if selected.Thumbnails {
		report(event{Type: "step", Text: "Checking the original Steam world and library archives"})
		if err := checkOriginalBaseArchives(ctx, game, originals, inputs); err != nil {
			return err
		}
	}
	if err := os.Mkdir(output, 0755); err != nil {
		return err
	}
	report(event{Type: "step", Text: "Building the base native executable"})
	exe := filepath.Join(output, "TS3W.exe")
	if err := buildSetupExecutable(ctx, stock, exe, selected, waterRoute); err != nil {
		return fmt.Errorf("building the base executable: %w", err)
	}
	var result manifest
	if selected.UI || selected.NoStore {
		managed, err := buildManagedWithOptions(ctx, game, filepath.Join(output, "packages"), selected, report)
		if err != nil {
			return err
		}
		result.Packages = append(result.Packages, managed)
	}
	if selected.UI {
		packages, err := buildInterfacePackages(ctx, game, cache, output, inputs, selected, report)
		if err != nil {
			return err
		}
		result.Packages = append(result.Packages, packages...)
	}
	if selected.Thumbnails {
		art := filepath.Join(output, "thumbnails")
		var args []string
		if originals != "" {
			args = []string{"-originals", originals}
		}
		if err := buildImageProfile(ctx, inputs, game, cache, "thumbnails", art, report, "build_base_thumbnail_profile.py",
			"base-thumbnail-profile.json.gz", "Building the base thumbnail archives", args...); err != nil {
			return fmt.Errorf("building the base thumbnails: %w", err)
		}
		data, err := os.ReadFile(filepath.Join(art, "manifest.json"))
		if err != nil {
			return err
		}
		var built struct {
			Packages []artifact `json:"packages"`
			Archives []artifact `json:"archives"`
		}
		if err := json.Unmarshal(data, &built); err != nil {
			return err
		}
		result.Packages = append(result.Packages, built.Packages...)
		result.Archives = built.Archives
	}
	sum, err := checksum(exe)
	if err != nil {
		return err
	}
	result.Exe = artifact{Source: exe, SHA: sum}
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(output, "manifest.json"), data, 0644)
}

func buildLayoutPackages(ctx context.Context, game, output string, selected components, report func(event)) ([]artifact, error) {
	layout := filepath.Join(output, "layouts")
	report(event{Type: "step", Text: "Building the UI layouts and atlas maps"})
	if err := buildExecutable(ctx, "build-layout-profile", "-game", game, "-output", layout, "-ui-scale="+selected.interfaceScale()); err != nil {
		return nil, fmt.Errorf("building the UI layouts: %w", err)
	}
	layouts, err := readBuildManifest(layout)
	if err != nil {
		return nil, err
	}
	return layouts.Packages, nil
}

func buildInterfacePackages(ctx context.Context, game, cache, output string, inputs fs.FS, selected components, report func(event)) ([]artifact, error) {
	layouts, err := buildLayoutPackages(ctx, game, output, selected, report)
	if err != nil {
		return nil, err
	}
	textures := filepath.Join(output, "standalone")
	if err := buildImageProfile(ctx, inputs, game, cache, "standalone", textures, report, "build_standalone_texture_profile.py",
		"standalone-texture-profile.json.gz", "Building the audited standalone UI textures"); err != nil {
		return nil, fmt.Errorf("building the standalone textures: %w", err)
	}
	standalone, err := readBuildManifest(textures)
	if err != nil {
		return nil, err
	}
	artworkDir := filepath.Join(output, "artwork")
	if err := buildImageProfile(ctx, inputs, game, cache, "artwork", artworkDir, report, "build_standalone_texture_profile.py",
		"artwork-texture-profile.json.gz", "Building model alpha and artwork edges"); err != nil {
		return nil, fmt.Errorf("building the artwork edges: %w", err)
	}
	artwork, err := readBuildManifest(artworkDir)
	if err != nil {
		return nil, err
	}
	atlasDir := filepath.Join(output, "atlas")
	if err := buildImageProfile(ctx, inputs, game, cache, "atlas", atlasDir, report, "build_atlas_texture_profile.py",
		"atlas-texture-profile.json.gz", "Building the atlas pages"); err != nil {
		return nil, fmt.Errorf("building the atlas pages: %w", err)
	}
	atlas, err := readBuildManifest(atlasDir)
	if err != nil {
		return nil, err
	}
	masksDir := filepath.Join(output, "masks")
	if err := buildImageProfile(ctx, inputs, game, cache, "standalone", masksDir, report, "build_standalone_texture_profile.py",
		"hit-mask-profile.json.gz", "Building the stock hit masks"); err != nil {
		return nil, fmt.Errorf("building the stock hit masks: %w", err)
	}
	masks, err := readBuildManifest(masksDir)
	if err != nil {
		return nil, err
	}
	specialDir := filepath.Join(output, "special")
	if err := buildImageProfile(ctx, inputs, game, cache, "", specialDir, report, "build_special_texture_profile.py",
		"special-texture-profile.zip", "Building the specialized frames and textures"); err != nil {
		return nil, fmt.Errorf("building the specialized textures: %w", err)
	}
	special, err := readBuildManifest(specialDir)
	if err != nil {
		return nil, err
	}
	packages := append(layouts, standalone.Packages...)
	packages = append(packages, artwork.Packages...)
	packages = append(packages, atlas.Packages...)
	packages = append(packages, masks.Packages...)
	return append(packages, special.Packages...), nil
}

func buildSelectedProfile(ctx context.Context, game, cache, output, stock string, inputs fs.FS, selected components, prior installation, report func(event)) (manifest, string, error) {
	var wrapperHash string
	var err error
	var waterRoute []byte
	if selected.Performance {
		waterRoute, err = readPackagedWaterRoute()
		if err != nil {
			return manifest{}, "", err
		}
	}
	if selected.D3D9On12 || selected.DXVK || prior.Files.DXVK != nil {
		if _, wrapperHash, err = dxvkDestination(game, prior.Files.DXVK); err != nil {
			return manifest{}, "", err
		}
	}
	var result manifest
	var roles string
	if (selected.UI || selected.Thumbnails) &&
		(selected.UI != prior.Options.UI || selected.Thumbnails != prior.Options.Thumbnails) {
		result, roles, err = buildHDProfile(ctx, game, cache, output, stock, inputs, selected, prior, len(waterRoute) != 0, report)
	} else {
		result, roles, err = buildChangedProfile(ctx, game, output, stock, selected, prior, len(waterRoute) != 0, report)
	}
	if err != nil {
		return manifest{}, "", err
	}
	if err := verifyNativeImage(filepath.Join(output, result.Exe.Source)); err != nil {
		return manifest{}, "", err
	}
	if len(waterRoute) != 0 {
		if err := os.WriteFile(filepath.Join(output, waterRouteName), waterRoute, 0644); err != nil {
			return manifest{}, "", err
		}
		result.WaterRoute = &artifact{Source: waterRouteName, SHA: dataDigest(waterRoute)}
		for _, library := range [...]struct {
			name string
			data []byte
		}{
			{routeAdmissionName, routeAdmissionDLL},
			{routeGatherName, routeGatherDLL},
		} {
			if err := os.WriteFile(filepath.Join(output, library.name), library.data, 0644); err != nil {
				return manifest{}, "", err
			}
		}
		result.RegionalRoute = &regionalRouteArtifacts{
			Admission: artifact{Source: routeAdmissionName, SHA: dataDigest(routeAdmissionDLL)},
			Gather:    artifact{Source: routeGatherName, SHA: dataDigest(routeGatherDLL)},
		}
	}
	if selected.DXVK {
		previous := prior.Options
		previous.UIScale = selected.UIScale
		if previous == selected && prior.Options.interfaceScale() != selected.interfaceScale() &&
			prior.Files.DXVK != nil && wrapperHash == prior.Files.DXVK.SHA {
			result.DXVK = prior.Files.DXVK
		} else {
			result.DXVK, err = stageDXVK(ctx, cache, output, report)
			if err != nil {
				return manifest{}, "", fmt.Errorf("preparing DXVK: %w", err)
			}
		}
	}
	data, err := json.Marshal(result)
	if err != nil {
		return manifest{}, "", err
	}
	if err := os.WriteFile(filepath.Join(output, "manifest-install.json"), data, 0644); err != nil {
		return manifest{}, "", err
	}
	return result, roles, nil
}

func buildChangedProfile(ctx context.Context, game, output, stock string, selected components, prior installation, waterRoute bool, report func(event)) (manifest, string, error) {
	if err := os.Mkdir(output, 0755); err != nil {
		return manifest{}, "", err
	}
	exe := filepath.Join(output, "TS3W.exe")
	input := exe
	result := manifest{}
	roles := ""
	if selected.UI {
		input = filepath.Join(output, "base.exe")
		roles = prior.Roles
	}
	if selected.UI || selected.Thumbnails {
		result.Archives = slices.Clone(prior.Files.Archives)
	}
	report(event{Type: "step", Text: "Building the executable for the selected components"})
	if err := buildSetupExecutable(ctx, stock, input, selected, waterRoute); err != nil {
		return result, "", err
	}
	if selected.UI {
		reportPath := filepath.Join(output, "ui-roles.json")
		if err := os.WriteFile(reportPath, []byte(roles), 0644); err != nil {
			return result, "", err
		}
		if err := buildExecutable(ctx, "patch-grouped-density", "-input", input, "-ui-roles", reportPath, "-output", exe); err != nil {
			return result, "", err
		}
	}
	scaleChanged := selected.UI && selected.interfaceScale() != prior.Options.interfaceScale()
	replacedLayouts := map[string]bool{}
	if scaleChanged {
		layouts, err := buildLayoutPackages(ctx, game, output, selected, report)
		if err != nil {
			return result, "", err
		}
		for _, row := range layouts {
			source, err := filepath.Rel(output, row.Source)
			if err != nil || !filepath.IsLocal(source) {
				return result, "", fmt.Errorf("built layout escaped the staging folder: %s", row.Source)
			}
			row.Source = filepath.ToSlash(source)
			result.Packages = append(result.Packages, row)
			replacedLayouts[row.Path] = true
		}
	}
	// Rebuild the managed UI package so Configure picks up fixes at the same scale.
	reuseManaged := !selected.UI && selected.NoStore && !prior.Options.UI && prior.Options.NoStore
	keepManaged := false
	for _, row := range prior.Files.Packages {
		if row.Path == legacyManagedPackagePath || replacedLayouts[row.Path] {
			continue
		}
		if row.Path == managedPackagePath {
			keepManaged = reuseManaged
			if keepManaged {
				result.Packages = append(result.Packages, row)
			}
		} else if selected.UI || selected.Thumbnails {
			result.Packages = append(result.Packages, row)
		}
	}
	if (selected.UI || selected.NoStore) && !keepManaged {
		row, err := buildManagedWithOptions(ctx, game, output, selected, report)
		if err != nil {
			return result, "", err
		}
		row.Source = row.Path
		result.Packages = append(result.Packages, row)
	}
	hash, err := checksum(exe)
	if err != nil {
		return result, "", err
	}
	result.Exe = artifact{Source: filepath.Base(exe), SHA: hash}
	return result, roles, nil
}

func buildHDProfile(ctx context.Context, game, cache, output, stock string, inputs fs.FS, selected components, prior installation, waterRoute bool, report func(event)) (manifest, string, error) {
	game, cache, output, err := buildPaths(game, cache, output)
	if err != nil {
		return manifest{}, "", err
	}
	if err := os.Mkdir(output, 0755); err != nil {
		return manifest{}, "", err
	}
	originals, err := stagedArchiveSources(ctx, game, output, prior.Files.Archives)
	if err != nil {
		return manifest{}, "", err
	}
	base, dlc := filepath.Join(output, "base"), filepath.Join(output, "dlc")
	if err := buildBaseWithOptions(ctx, game, cache, base, stock, originals, inputs, selected, waterRoute, report); err != nil {
		return manifest{}, "", err
	}
	if err := buildDLCWithStock(ctx, game, cache, filepath.Join(base, "manifest.json"), dlc, stock, originals, selected, inputs, report); err != nil {
		return manifest{}, "", err
	}
	result, err := readBuildManifest(base)
	if err != nil {
		return manifest{}, "", err
	}
	archiveManifest, err := os.ReadFile(filepath.Join(dlc, "archives", "manifest.json"))
	if err != nil {
		return manifest{}, "", err
	}
	var added struct {
		Archives []artifact `json:"archives"`
	}
	if err := json.Unmarshal(archiveManifest, &added); err != nil {
		return manifest{}, "", err
	}
	result.Exe.Source = filepath.Join(dlc, "TS3W.exe")
	result.Exe.SHA, err = checksum(result.Exe.Source)
	if err != nil {
		return manifest{}, "", err
	}
	result.Archives = append(result.Archives, added.Archives...)
	if err := relativeSources(output, &result); err != nil {
		return manifest{}, "", err
	}
	roles, err := os.ReadFile(filepath.Join(dlc, "archives", "ui-roles.json"))
	if err != nil {
		return manifest{}, "", err
	}
	return result, string(roles), nil
}

// Build changed combinations from stock bytes even when both components share
// the currently modified archive. Only files owned by this receipt qualify.
func stagedArchiveSources(ctx context.Context, game, output string, archives []artifact) (string, error) {
	if len(archives) == 0 {
		return "", nil
	}
	sources := make(map[string]string)
	for _, row := range archives {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		product, _ := archiveProduct(row.Path)
		if product != "" && !installedProduct(game, product) {
			continue
		}
		original, err := originalPath(game, row.Path)
		if err != nil {
			return "", err
		}
		if err := sameFile(original, row.Original); err != nil {
			return "", err
		}
		sources[row.Path] = original
	}
	data, err := json.Marshal(sources)
	if err != nil {
		return "", err
	}
	filename := filepath.Join(output, "original-archives.json")
	return filename, os.WriteFile(filename, data, 0644)
}

func relativeSources(root string, files *manifest) error {
	rel := func(row *artifact) error {
		path, err := filepath.Rel(root, row.Source)
		if err != nil || !filepath.IsLocal(path) {
			return fmt.Errorf("built artifact escaped the staging folder: %s", row.Source)
		}
		row.Source = filepath.ToSlash(path)
		return nil
	}
	if err := rel(&files.Exe); err != nil {
		return err
	}
	for _, rows := range [][]artifact{files.Packages, files.Archives} {
		for i := range rows {
			if err := rel(&rows[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func readBuildManifest(directory string) (manifest, error) {
	data, err := os.ReadFile(filepath.Join(directory, "manifest.json"))
	if err != nil {
		return manifest{}, err
	}
	var result manifest
	if err := json.Unmarshal(data, &result); err != nil {
		return manifest{}, err
	}
	return result, nil
}
