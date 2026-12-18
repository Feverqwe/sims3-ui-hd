package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallConfigureAndRemovePreservesOtherMods(t *testing.T) {
	temp := func() string {
		dir, err := resolvedDirectory(t.TempDir(), false)
		if err != nil {
			t.Fatal(err)
		}
		return dir
	}
	game, profile, build := temp(), temp(), temp()
	write := func(root, name, value string) {
		t.Helper()
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(root, name, value string) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil || string(got) != value {
			t.Fatalf("%s = %q, %v; want %q", name, got, err, value)
		}
	}
	const archive = "Thumbnails/AllThumbnails.package"
	const packageName = legacyManagedPackagePath
	const cfg = "Mods/Resource.cfg"
	const existingCfg = "Priority 500\r\nPackedFile User/Other.package"
	const foreign = "Mods/User/Other.package"
	exeSHA := dataDigest([]byte("stock exe"))
	stock := func(name string, expected string) artifact {
		return artifact{Path: name, Source: name, SHA: dataDigest([]byte("hd " + name)), Original: dataDigest([]byte(expected))}
	}
	for name, content := range map[string]string{gameEXE: "stock exe", archive: "stock thumbnails"} {
		write(game, name, content)
		write(build, name, "hd "+name)
	}
	write(profile, cfg, existingCfg)
	write(profile, foreign, "other mod")
	write(build, packageName, "hd "+packageName)
	overlay := stock(packageName, "")
	overlay.Priority = 1080
	next := installation{Profile: profile, Options: defaultComponents,
		Files: manifest{Exe: stock(gameEXE, "stock exe"), Archives: []artifact{stock(archive, "stock thumbnails")}, Packages: []artifact{overlay}}}
	run := func(before installation, hash string, after installation, remove bool) installation {
		t.Helper()
		plan, obsolete, err := reconcile(game, profile, build, hash, before, after, remove)
		if err != nil {
			t.Fatal(err)
		}
		if err := publish(context.Background(), plan, func(event) {}, func() {}); err != nil {
			t.Fatal(err)
		}
		for _, file := range obsolete {
			if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		state, _, err := loadInstallation(game, profile, exeSHA)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}

	prior := run(installation{}, "", next, false)
	check(game, archive, "hd "+archive)
	check(game, stateFolder+"/originals/"+archive, "stock thumbnails")
	check(profile, foreign, "other mod")
	cfgData, err := os.ReadFile(filepath.Join(profile, filepath.FromSlash(cfg)))
	if err != nil {
		t.Fatal(err)
	}
	// An unrelated mod is added after setup. Both transitions must preserve it.
	const added = "Priority 700\r\nPackedFile User/Another.package\r\n"
	write(profile, cfg, string(cfgData)+added)
	_, priorHash, err := loadInstallation(game, profile, exeSHA)
	if err != nil {
		t.Fatal(err)
	}
	write(build, packageName, "scaled "+packageName)
	scaled := prior
	scaled.Options.UIScale = "1.5"
	scaledOverlay := overlay
	scaledOverlay.SHA = dataDigest([]byte("scaled " + packageName))
	scaled.Files.Packages = []artifact{scaledOverlay}
	prior = run(prior, priorHash, scaled, false)
	check(profile, "Mods/Sims3UIHD/"+packageName, "scaled "+packageName)
	check(profile, cfg, string(cfgData)+added)
	_, priorHash, err = loadInstallation(game, profile, exeSHA)
	if err != nil {
		t.Fatal(err)
	}
	write(build, managedPackagePath, "hd "+managedPackagePath)
	back := prior
	back.Options.UIScale = ""
	renamedOverlay := stock(managedPackagePath, "")
	renamedOverlay.Priority = overlay.Priority
	back.Files.Packages = []artifact{renamedOverlay}
	prior = run(prior, priorHash, back, false)
	check(profile, "Mods/"+ManagedModListPath, "hd "+managedPackagePath)
	renamedConfig, err := os.ReadFile(filepath.Join(profile, filepath.FromSlash(cfg)))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(renamedConfig); !strings.Contains(text, "PackedFile "+ManagedModListPath+"\r\n") ||
		strings.Contains(text, packageName) || !strings.Contains(text, existingCfg) || !strings.Contains(text, added) {
		t.Fatalf("configuration did not replace only the Setup package: %q", text)
	}
	if _, err := os.Stat(filepath.Join(profile, "Mods", modFolder, filepath.FromSlash(packageName))); !os.IsNotExist(err) {
		t.Fatalf("legacy managed package still present: %v", err)
	}
	_, priorHash, err = loadInstallation(game, profile, exeSHA)
	if err != nil {
		t.Fatal(err)
	}
	write(build, "fps.exe", "fps only")
	changed := installation{Profile: profile, Options: components{FPS: true}, OriginalConfig: prior.OriginalConfig,
		Files: manifest{Exe: artifact{Source: "fps.exe", SHA: dataDigest([]byte("fps only")), Original: exeSHA}}}
	prior = run(prior, priorHash, changed, false)
	check(game, gameEXE, "fps only")
	check(game, archive, "stock thumbnails")
	check(profile, cfg, existingCfg+"\r\n"+added)
	if _, err := os.Stat(filepath.Join(profile, "Mods", filepath.FromSlash(ManagedModListPath))); !os.IsNotExist(err) {
		t.Fatalf("managed package still present: %v", err)
	}
	_, priorHash, err = loadInstallation(game, profile, exeSHA)
	if err != nil {
		t.Fatal(err)
	}
	run(prior, priorHash, installation{}, true)
	check(game, gameEXE, "stock exe")
	check(profile, cfg, existingCfg+"\r\n"+added)
	check(profile, foreign, "other mod")
}

func TestPublishRestoresFilesAfterAnApplyFailure(t *testing.T) {
	root := t.TempDir()
	first, second, existing := filepath.Join(root, "first"), filepath.Join(root, "second"), filepath.Join(root, "existing")
	for _, name := range []string{first, second, existing} {
		if err := os.WriteFile(name, []byte("original"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	item := func(target string) transfer {
		return transfer{target: target, expected: dataDigest([]byte("original")), sha: dataDigest([]byte("new")), data: []byte("new")}
	}
	b := item(second)
	b.preserve = existing
	if err := publish(context.Background(), plan{transfers: []transfer{item(first), b}}, func(event) {}, func() {}); err == nil {
		t.Fatal("expected the second write to fail")
	}
	for _, name := range []string{first, second, existing} {
		if err := sameFile(name, dataDigest([]byte("original"))); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConfigureAndRemoveManagesOnlyTheInstalledDXVK(t *testing.T) {
	temp := func() string {
		dir, err := resolvedDirectory(t.TempDir(), false)
		if err != nil {
			t.Fatal(err)
		}
		return dir
	}
	game, profile, build := temp(), temp(), temp()
	target := filepath.Join(game, filepath.FromSlash(dxvkDLL))
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		t.Fatal(err)
	}
	wrapper := func(contents string) installation {
		t.Helper()
		const name = "d3d9.dll"
		if err := os.WriteFile(filepath.Join(build, name), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
		return installation{Profile: profile, Options: components{DXVK: true},
			Files: manifest{DXVK: &artifact{Source: name, SHA: dataDigest([]byte(contents))}}}
	}
	apply := func(after installation, remove bool) {
		t.Helper()
		before, digest, err := loadInstallation(game, profile, "")
		if err != nil {
			t.Fatal(err)
		}
		changes, _, err := reconcile(game, profile, build, digest, before, after, remove)
		if err != nil {
			t.Fatal(err)
		}
		if err := publish(context.Background(), changes, func(event) {}, func() {}); err != nil {
			t.Fatal(err)
		}
		expected := ""
		if after.Files.DXVK != nil {
			expected = after.Files.DXVK.SHA
		}
		if err := sameFile(target, expected); err != nil {
			t.Fatal(err)
		}
	}
	apply(wrapper("first DXVK"), false)
	apply(wrapper("updated DXVK"), false)
	apply(installation{Profile: profile, Options: components{D3D9On12: true}}, false)
	apply(wrapper("updated DXVK"), false)
	apply(installation{}, true)

	if err := os.WriteFile(target, []byte("other graphics wrapper"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reconcile(game, profile, build, "", installation{}, wrapper("DXVK"), false); err == nil {
		t.Fatal("installing DXVK over another wrapper succeeded")
	}
	if err := sameFile(target, dataDigest([]byte("other graphics wrapper"))); err != nil {
		t.Fatal(err)
	}
}

func TestWaterRouteUpgradeDisableAndOwnership(t *testing.T) {
	temp := func() string {
		t.Helper()
		dir, err := resolvedDirectory(t.TempDir(), false)
		if err != nil {
			t.Fatal(err)
		}
		return dir
	}
	game, profile, build := temp(), temp(), temp()
	target := filepath.Join(game, filepath.FromSlash(waterRoutePath))
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	next := func(contents string) installation {
		t.Helper()
		selected := installation{Profile: profile, Options: components{Performance: contents != ""}}
		if contents != "" {
			write(filepath.Join(build, waterRouteName), contents)
			selected.Files.WaterRoute = &artifact{Source: waterRouteName, SHA: dataDigest([]byte(contents))}
		}
		return selected
	}
	regional := func(contents string) installation {
		t.Helper()
		selected := next(contents)
		write(filepath.Join(build, routeAdmissionName), contents+" admission")
		write(filepath.Join(build, routeGatherName), contents+" gather")
		selected.Files.RegionalRoute = &regionalRouteArtifacts{
			Admission: artifact{Source: routeAdmissionName, SHA: dataDigest([]byte(contents + " admission"))},
			Gather:    &artifact{Source: routeGatherName, SHA: dataDigest([]byte(contents + " gather"))},
		}
		return selected
	}
	apply := func(desired installation, remove bool) {
		t.Helper()
		old, digest, err := loadInstallation(game, profile, "")
		if err != nil {
			t.Fatal(err)
		}
		changes, _, err := reconcile(game, profile, build, digest, old, desired, remove)
		if err != nil {
			t.Fatal(err)
		}
		if err := publish(context.Background(), changes, func(event) {}, func() {}); err != nil {
			t.Fatal(err)
		}
		expected := ""
		if desired.Files.WaterRoute != nil {
			expected = desired.Files.WaterRoute.SHA
		}
		if err := sameFile(target, expected); err != nil {
			t.Fatal(err)
		}
		var admission, gather string
		if routes := desired.Files.RegionalRoute; routes != nil {
			admission = routes.Admission.SHA
			if routes.Gather != nil {
				gather = routes.Gather.SHA
			}
		}
		for name, hash := range map[string]string{routeAdmissionName: admission, routeGatherName: gather} {
			if err := sameFile(filepath.Join(filepath.Dir(target), name), hash); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Receipts from the previous release could enable performance with no companion.
	apply(installation{Profile: profile, Options: components{Performance: true}}, false)
	apply(next("version one"), false)
	legacy := filepath.Join(game, filepath.FromSlash(legacyWaterRoutePath))
	if err := os.Rename(target, legacy); err != nil {
		t.Fatal(err)
	}
	apply(regional("version two"), false)
	if err := sameFile(legacy, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(target), routeGatherName)); err != nil {
		t.Fatal(err)
	}
	apply(regional("version two"), false)
	unified := regional("version two")
	unified.Files.RegionalRoute.Gather = nil
	apply(unified, false)
	apply(unified, false)
	apply(next("version two"), false)
	apply(next(""), false)
	apply(regional("version three"), false)
	apply(installation{}, true)

	write(target, "foreign library")
	foreign := dataDigest([]byte("foreign library"))
	if _, _, err := reconcile(game, profile, build, "", installation{}, next("version two"), false); err == nil {
		t.Fatal("installing over a foreign library succeeded")
	}
	if err := sameFile(target, foreign); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	foreignGather := filepath.Join(filepath.Dir(target), routeGatherName)
	write(foreignGather, "foreign library")
	if _, _, err := reconcile(game, profile, build, "", installation{}, regional("version three"), false); err == nil {
		t.Fatal("installing regional routing over a foreign library succeeded")
	}
	if err := sameFile(foreignGather, foreign); err != nil {
		t.Fatal(err)
	}
}
