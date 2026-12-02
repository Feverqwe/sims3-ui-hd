package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const TextureCacheMissExit = 42

type event struct {
	Type     string         `json:"type"`
	Text     string         `json:"text,omitempty"`
	Field    string         `json:"field,omitempty"`
	Path     string         `json:"path,omitempty"`
	Value    int            `json:"value"`
	Total    int            `json:"total,omitempty"`
	Settings *setupSettings `json:"settings,omitempty"`
}

type contextReader struct {
	context.Context
	io.Reader
}

func (r contextReader) Read(b []byte) (int, error) {
	if err := r.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(b)
}

func setupContext(input io.Reader) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		io.Copy(io.Discard, input)
		cancel()
	}()
	return ctx, cancel
}

func prepare(ctx context.Context, item transfer) (string, error) {
	if err := os.MkdirAll(filepath.Dir(item.target), 0755); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(filepath.Dir(item.target), ".sims3uihd-*.tmp")
	if err != nil {
		return "", err
	}
	temp := file.Name()
	keep := false
	defer func() {
		if !keep {
			file.Close()
			os.Remove(temp)
		}
	}()

	var reader io.Reader = bytes.NewReader(item.data)
	if item.source != "" {
		input, err := os.Open(item.source)
		if err != nil {
			return "", err
		}
		defer input.Close()
		reader = input
	}
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, hash), contextReader{ctx, reader}); err != nil {
		return "", err
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != item.sha {
		return "", fmt.Errorf("prepared file has the wrong checksum: %s", item.source)
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	keep = true
	return temp, nil
}

func publish(ctx context.Context, plan plan, report func(event), prepared func()) error {
	if err := gameClosed(); err != nil {
		return err
	}
	staged := make([]string, 0, len(plan.transfers))
	defer func() {
		for i, name := range staged {
			if name != "" && !plan.transfers[i].restore {
				os.Remove(name)
			}
		}
	}()
	report(event{Type: "step", Text: "Checking and preparing installation files"})
	for i, item := range plan.transfers {
		temp := ""
		if item.restore {
			if err := sameFile(item.source, item.sha); err != nil {
				return err
			}
			temp = item.source
		} else if item.sha != "" {
			var err error
			temp, err = prepare(ctx, item)
			if err != nil {
				return err
			}
		}
		staged = append(staged, temp)
		report(event{Type: "count", Value: i + 1, Total: len(plan.transfers)})
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := gameClosed(); err != nil {
		return err
	}
	for _, item := range plan.transfers {
		sum, err := optionalChecksum(item.target)
		if err != nil {
			return err
		}
		if sum != item.expected {
			return fmt.Errorf("%s changed while installation was being prepared", item.target)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	prepared()
	report(event{Type: "step", Text: "Applying the verified files"})
	type appliedChange struct {
		item transfer
		old  string
		new  bool
	}
	var applied []appliedChange
	restore := func(failure error) error {
		for i := len(applied) - 1; i >= 0; i-- {
			change := applied[i]
			if change.new {
				if change.item.restore {
					failure = errors.Join(failure, os.Rename(change.item.target, change.item.source))
				} else {
					failure = errors.Join(failure, os.Remove(change.item.target))
				}
			}
			if change.old != "" {
				failure = errors.Join(failure, os.Rename(change.old, change.item.target))
			}
		}
		return failure
	}
	for i, item := range plan.transfers {
		change := appliedChange{item: item}
		if item.expected != "" {
			old, err := displacementPath(item)
			if err != nil {
				return restore(err)
			}
			if err := os.Rename(item.target, old); err != nil {
				return restore(err)
			}
			change.old = old
		}
		applied = append(applied, change)
		if item.sha != "" {
			if err := os.Rename(staged[i], item.target); err != nil {
				return restore(fmt.Errorf("could not replace %s: %w", item.target, err))
			}
			applied[len(applied)-1].new = true
		}
	}
	for _, change := range applied {
		if change.old != "" && change.item.preserve == "" {
			os.Remove(change.old)
		}
	}
	return nil
}

func displacementPath(item transfer) (string, error) {
	if item.preserve != "" {
		if err := os.MkdirAll(filepath.Dir(item.preserve), 0755); err != nil {
			return "", err
		}
		if _, err := os.Lstat(item.preserve); !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("the saved original path already exists: %s", item.preserve)
		}
		return item.preserve, nil
	}
	file, err := os.CreateTemp(filepath.Dir(item.target), ".sims3uihd-previous-*")
	if err != nil {
		return "", err
	}
	name := file.Name()
	return name, errors.Join(file.Close(), os.Remove(name))
}

func resolvedDirectory(dir string, allowMissing bool) (string, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if allowMissing && errors.Is(err, os.ErrNotExist) && filepath.Dir(absolute) != absolute {
		if _, err := os.Lstat(absolute); !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("could not resolve the profile directory %s", absolute)
		}
		parent, err := resolvedDirectory(filepath.Dir(absolute), true)
		if err != nil {
			return "", err
		}
		return filepath.Join(parent, filepath.Base(absolute)), nil
	}
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	return resolved, nil
}

func Run(args []string, input io.Reader, output io.Writer, stockExe string, inputs fs.FS) int {
	encoder := json.NewEncoder(output)
	report := func(e event) { _ = encoder.Encode(e) }
	fail := func(field string, err error) int {
		report(event{Type: "error", Field: field, Text: err.Error()})
		return 1
	}
	if len(args) == 0 {
		return fail("", errors.New("expected setup subcommand"))
	}
	switch args[0] {
	case "inspect", "install", "configure", "remove", "prepare-model", "prepare-inference", "build-dlc", "build-base-components", "build-managed", "build-profile":
	case "import-textures", "export-textures":
	default:
		return fail("", fmt.Errorf("unknown setup subcommand %q", args[0]))
	}
	flags := flag.NewFlagSet("setup "+args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	game := flags.String("game", "", "Steam game folder")
	profile := flags.String("profile", "", "The Sims 3 Documents folder")
	cache := flags.String("cache", "", "texture cache directory")
	selected := defaultComponents
	var renderer string
	switch args[0] {
	case "install", "configure", "build-profile":
		selected.flags(flags)
		flags.StringVar(&renderer, "renderer", "", "graphics API: d3d9, d3d12 or dxvk")
	}
	var baseManifest, stage *string
	var archive *string
	if args[0] == "import-textures" || args[0] == "export-textures" {
		archive = flags.String("archive", "", "texture archive ZIP file")
	}
	if args[0] == "build-dlc" {
		baseManifest = flags.String("base-manifest", "", "manifest from the base game build")
	}
	switch args[0] {
	case "build-dlc", "build-base-components", "build-managed", "build-profile":
		stage = flags.String("output", "", "new build staging directory")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return fail("", err)
	}
	if flags.NArg() != 0 {
		return fail("", errors.New("unexpected setup arguments"))
	}
	if *cache == "" {
		dir := os.Getenv("SETUP_EXE_DIR")
		if dir == "" {
			exe, err := os.Executable()
			if err != nil {
				return fail("cache", err)
			}
			dir = filepath.Dir(exe)
		}
		*cache = filepath.Join(dir, "Sims3UIHDCache")
		report(event{Type: "field", Field: "cache", Path: *cache})
	}
	if archive != nil {
		if !filepath.IsAbs(*archive) {
			return fail("", errors.New("choose an absolute path for the texture archive"))
		}
		exporting := args[0] == "export-textures"
		cacheRoot, err := resolvedDirectory(*cache, !exporting)
		if err != nil {
			return fail("cache", err)
		}
		unlock, err := lockSetup()
		if err != nil {
			return fail("cache", err)
		}
		defer unlock()
		ctx, cancel := setupContext(input)
		defer cancel()
		if exporting {
			report(event{Type: "step", Text: "Exporting textures"})
			err = exportTextures(ctx, cacheRoot, *archive, report)
		} else {
			report(event{Type: "step", Text: "Importing textures"})
			err = importTextures(ctx, cacheRoot, *archive, report)
		}
		if errors.Is(err, context.Canceled) {
			report(event{Type: "stopped"})
			return 2
		}
		if err != nil {
			return fail("", err)
		}
		report(event{Type: "textures-transferred", Path: *archive})
		return 0
	}
	if args[0] == "prepare-model" {
		model, err := prepareModel(context.Background(), *cache, report)
		if err != nil {
			return fail("cache", err)
		}
		report(event{Type: "model-ready", Path: model})
		return 0
	}
	if args[0] == "prepare-inference" {
		unlock, err := lockSetup()
		if err != nil {
			return fail("cache", err)
		}
		defer unlock()
		python, err := inferenceTools(context.Background(), *cache, report)
		if err != nil {
			return fail("cache", err)
		}
		report(event{Type: "inference-ready", Path: python})
		return 0
	}
	if *game == "" {
		*game = findGame()
		if *game != "" {
			report(event{Type: "field", Field: "game", Path: *game})
		}
	}
	if *profile == "" {
		*profile = findProfile()
		if *profile != "" {
			report(event{Type: "field", Field: "profile", Path: *profile})
		}
	}
	if err := gameVersion(*game); err != nil {
		return fail("game", err)
	}
	if stage != nil {
		if *stage == "" || (baseManifest != nil && *baseManifest == "") {
			return fail("", errors.New("the build staging and required inputs must be supplied"))
		}
		unlock, err := lockSetup()
		if err != nil {
			return fail("cache", err)
		}
		defer unlock()
		ctx := context.Background()
		switch args[0] {
		case "build-base-components":
			err = buildBaseComponents(ctx, *game, *cache, *stage, inputs, report)
		case "build-managed":
			err = buildManaged(ctx, *game, *cache, *stage, inputs, report)
		case "build-dlc":
			err = buildDLC(ctx, *game, *cache, *baseManifest, *stage, inputs, report)
		case "build-profile":
			if err := selected.selectRenderer(renderer); err != nil {
				return fail("renderer", err)
			}
			if err := selected.normalizeUIScale(); err != nil {
				return fail("ui-scale", err)
			}
			_, _, err = buildSelectedProfile(ctx, *game, *cache, *stage, filepath.Join(*game, filepath.FromSlash(gameEXE)), inputs, selected, installation{}, report)
		}
		if err != nil {
			return fail("", err)
		}
		report(event{Type: "build-ready", Path: *stage})
		return 0
	}
	if *profile == "" {
		return fail("profile", errors.New("select the Sims 3 Documents folder"))
	}
	gameRoot, err := resolvedDirectory(*game, false)
	if err != nil {
		return fail("game", err)
	}
	var cacheRoot string
	if args[0] != "remove" {
		cacheRoot, err = resolvedDirectory(*cache, true)
		if err != nil {
			return fail("cache", err)
		}
		if relative, err := filepath.Rel(gameRoot, cacheRoot); err == nil && filepath.IsLocal(relative) {
			return fail("cache", errors.New("the cache must be outside the Steam game folder"))
		}
	}
	profileRoot, err := resolvedDirectory(*profile, true)
	if err != nil {
		return fail("profile", err)
	}
	prior, priorHash, err := loadInstallation(gameRoot, profileRoot, stockExe)
	if err != nil {
		return fail("profile", err)
	}
	if args[0] == "inspect" {
		if priorHash != "" {
			report(event{Type: "installed", Settings: prior.Options.settings()})
			return 0
		}
		if err := checkOriginalExecutable(gameRoot, stockExe); err != nil {
			return fail("game", err)
		}
		report(event{Type: "ready", Text: "The original Steam executable was found. Close the game before installing."})
		return 0
	}

	removing := args[0] == "remove"
	stages := 4 // Validate, build, prepare files, apply.
	if removing {
		stages-- // Removal restores files without building.
	}
	completed := 0
	report(event{Type: "overall", Value: completed, Total: stages})
	advance := func() {
		completed++
		report(event{Type: "overall", Value: completed, Total: stages})
	}
	report(event{Type: "step", Text: "Checking the game and selected components"})

	ctx, cancel := setupContext(input)
	defer cancel()
	unlock, err := lockSetup()
	if err != nil {
		return fail("", err)
	}
	defer unlock()
	if _, err := within(profileRoot, "Mods"); err != nil {
		return fail("profile", err)
	}
	if err := gameClosed(); err != nil {
		return fail("game", err)
	}
	// Inspect can run alongside another application, but operations must
	// reread the receipt under the setup lock.
	prior, priorHash, err = loadInstallation(gameRoot, profileRoot, stockExe)
	if err != nil {
		return fail("profile", err)
	}
	if (removing || args[0] == "configure") && priorHash == "" {
		return fail("game", errors.New("no installation managed by this version of Setup was found"))
	}
	if args[0] == "install" && priorHash != "" {
		return fail("game", errors.New("the mod is already installed. Choose Configure to change the components"))
	}
	if args[0] == "configure" {
		if err := applyUnspecifiedOptions(flags, prior.Options); err != nil {
			return fail("", err)
		}
	}
	if err := selected.selectRenderer(renderer); err != nil {
		return fail("renderer", err)
	}
	if err := selected.normalizeUIScale(); err != nil {
		return fail("ui-scale", err)
	}
	if !removing && selected == (components{}) {
		return fail("", errors.New("select at least one component or choose Remove mod"))
	}
	advance()

	var next installation
	var buildRoot string
	next.Profile, next.Options, next.OriginalConfig = profileRoot, selected, prior.OriginalConfig
	if !removing {
		stockPath, err := originalExecutable(gameRoot, stockExe, prior)
		if err != nil {
			return fail("game", err)
		}
		if err := os.MkdirAll(cacheRoot, 0755); err != nil {
			return fail("cache", err)
		}
		scratch, err := os.MkdirTemp(cacheRoot, ".install-")
		if err != nil {
			return fail("cache", err)
		}
		defer os.RemoveAll(scratch)
		buildRoot = filepath.Join(scratch, "build")
		next.Files, next.Roles, err = buildSelectedProfile(ctx, gameRoot, cacheRoot, buildRoot, stockPath, inputs, selected, prior, report)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				report(event{Type: "stopped"})
				return 2
			}
			return fail("", err)
		}
		if next.Files.Exe.SHA == stockExe {
			next.Files.Exe = artifact{}
		} else {
			next.Files.Exe.Original = stockExe
		}
		advance()
	}
	planned, obsolete, err := reconcile(gameRoot, profileRoot, buildRoot, priorHash, prior, next, removing)
	if err == nil {
		err = publish(ctx, planned, report, advance)
	}
	if errors.Is(err, context.Canceled) {
		report(event{Type: "stopped"})
		return 2
	}
	if err != nil {
		return fail("", err)
	}
	for _, backup := range obsolete {
		if err := os.Remove(backup); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "Could not remove the unused stock backup %s: %v\n", backup, err)
		}
	}
	advance()
	if removing {
		report(event{Type: "removed"})
	} else {
		report(event{Type: "installed", Settings: selected.settings()})
	}
	return 0
}

func checkOriginalExecutable(game, expected string) error {
	exe, err := within(game, "Game/Bin/TS3W.exe")
	if err != nil {
		return err
	}
	sum, err := checksum(exe)
	if err != nil {
		return fmt.Errorf("could not read the Steam executable: %w", err)
	}
	if sum != expected {
		return errors.New("TS3W.exe differs from the original Steam executable. Verify the game files in Steam")
	}
	return nil
}
