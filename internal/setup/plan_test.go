package setup

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreparedInstallPreservesOtherModsAndSkipsAbsentDLC(t *testing.T) {
	root, err := resolvedDirectory(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	game := filepath.Join(root, "game")
	profile := filepath.Join(root, "profile")
	build := filepath.Join(root, "build")
	write := func(root, name, data string) {
		t.Helper()
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(root, name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	sum := func(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
	const existing = "Priority 500\nPackedFile Packages/*.package\n"
	write(profile, "Mods/Resource.cfg", existing)
	write(profile, "Mods/Packages/other.package", "other mod")
	write(game, "Game/Bin/TS3W.exe", "stock exe")
	write(game, "EP5/Game/Bin/skuversion.txt", "Pets marker")
	write(game, "EP5/GameData/Shared/Packages/FullBuild0.package", "stock pets")
	write(game, "EP10/GameData/Shared/Packages/DeltaBuild.package", "unused shared delta")
	write(build, "payload/app.exe", "patched exe")
	write(build, "payload/ui.package", "layout")
	write(build, "payload/pets.package", "wrong payload")
	files := manifest{
		Exe:      artifact{Source: "payload/app.exe", SHA: sum("patched exe")},
		Packages: []artifact{{Source: "payload/ui.package", Path: "Overrides/ui.package", SHA: sum("layout"), Priority: 1001}},
		Archives: []artifact{
			{Path: "EP5/GameData/Shared/Packages/FullBuild0.package", Source: "payload/pets.package", Original: sum("stock pets"), SHA: sum("pets HD")},
			{Path: "EP10/GameData/Shared/Packages/DeltaBuild.package", Source: "payload/ep10.package", Original: sum("unused shared delta"), SHA: sum("EP10 HD")},
		},
	}
	makePlan := func() plan {
		t.Helper()
		result, err := buildPlan(game, profile, build, sum("stock exe"), files)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	report := func(event) {}
	if err := publish(context.Background(), makePlan(), report, func() {}); err == nil {
		t.Fatal("published a build with a corrupted selected archive")
	}
	if read(game, "Game/Bin/TS3W.exe") != "stock exe" || read(profile, "Mods/Resource.cfg") != existing {
		t.Fatal("the failed preparation changed the game")
	}
	write(build, "payload/pets.package", "pets HD")
	initial := makePlan()
	if initial.omitted != 1 {
		t.Fatalf("expected one omitted archive, got %d", initial.omitted)
	}
	if err := publish(context.Background(), initial, report, func() {}); err != nil {
		t.Fatal(err)
	}
	if read(game, "Game/Bin/TS3W.exe") != "patched exe" ||
		read(game, "EP5/GameData/Shared/Packages/FullBuild0.package") != "pets HD" ||
		read(game, "EP10/GameData/Shared/Packages/DeltaBuild.package") != "unused shared delta" ||
		read(profile, "Mods/Packages/other.package") != "other mod" ||
		read(profile, "Mods/Sims3UIHD/Overrides/ui.package") != "layout" {
		t.Fatal("the independently staged files were not installed as selected")
	}
	if cfg := read(profile, "Mods/Resource.cfg"); !strings.HasPrefix(cfg, existing) ||
		!strings.Contains(cfg, "Priority 1001\r\nPackedFile Sims3UIHD/Overrides/ui.package\r\n") {
		t.Fatalf("existing or installed Resource.cfg entries were lost: %q", cfg)
	}
	if again := makePlan(); len(again.transfers) != 0 {
		t.Fatal("reinstalling the same build would write files again")
	}
}
