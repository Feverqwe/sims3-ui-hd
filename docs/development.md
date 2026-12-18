# The Sims 3 UI HD development guide

Build the portable Windows installer or rebuild individual components against a matching Steam installation. Run the build commands from the repository root. For installation and configuration, see the [Setup guide](../installer/README.md).

## Build Setup on Windows

Use the Go version in [go.mod](../go.mod) or later, CMake 3.21 or later, and the 64-bit Qt MinGW kit used by [CI](../installer/ci-qt.ps1). Put the Qt `bin` directory and its matching MinGW tools on PATH. Set `QT_ROOT_DIR` to the Qt kit directory.

### Build the routing library

For the full release profile, build the companion Windows x86 DLL from the same checkout in WSL with the MinGW-w64 i686 Win32 compiler on PATH.

```sh
mkdir -p work/scratch
GOOS=windows GOARCH=386 CGO_ENABLED=1 CC=i686-w64-mingw32-gcc-win32 \
  CGO_CFLAGS="-O2 -msse2 -DSIMS3UIHD_LOCAL_OWN_PROJECTION -DSIMS3UIHD_LOCAL_OWN_APPEND -DSIMS3UIHD_LOCAL_OWN_LINK_WALK -DSIMS3UIHD_LOCAL_FUSED_RELAX" \
  go build -trimpath -tags routewaterlocal -buildmode=c-shared -ldflags="-s -w -extldflags=-static" \
  -o work/scratch/Sims3UIHDRoute.dll ./cmd/route-water
```

See the [regional routing library guide](../patches/route-runtime/README.md) to rebuild the admission library embedded in the backend.

### Package Setup

In Windows PowerShell, build and package the backend with the DLL from the previous step.

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -trimpath -o work/scratch/setup-backend.exe .
./installer/package.ps1 -Backend work/scratch/setup-backend.exe `
    -WaterRouteDLL work/scratch/Sims3UIHDRoute.dll
```

The build writes `work/Sims3UIHD-Setup.exe` by default. Its sibling `Sims3UIHDCache` is the default cache. Use `-Output` to write the EXE elsewhere. For a local build with the reduced routing profile, omit `-WaterRouteDLL`.

### Routing diagnostics and standalone builds

For a diagnostic build, append `routewaterdebug` to the DLL build tags to write `route.jsonl` next to the DLL. To log the stock planner, add `-fix-performance -log-native-routes` to `build-native-profile` and place the diagnostic DLL beside the resulting executable. Stock planner records have `engine` set to `stock`.

For standalone world reachability checks, add the `routewaterfrontier` tag when building the DLL for the routing workbench.

For a standalone executable with the full routing profile, pass `-fix-performance -route-runtime` to `build-native-profile` and place `Sims3UIHDRoute.dll` and the [admission DLL](../patches/route-runtime/README.md#admission-library) beside the executable.

### Prepare the texture cache tools

Run `./work/scratch/setup-backend.exe setup prepare-inference -cache work/Sims3UIHDCache` to prepare portable Python and its dependencies. Use `prepare-model` with the same cache path to verify or download IllustrationJaNai.

## Checks

Run the Go checks from the repository root. CI runs them on Windows with CGO disabled.

```sh
go vet ./...
go test ./...
```

## Build the CLI

Use Go at the version required by [go.mod](../go.mod) or later. Run the commands from the repository root. In Windows PowerShell, set `$game` to your installation folder.

```powershell
$game = 'D:\SteamLibrary\steamapps\common\The Sims 3'
$inputExe = Join-Path $game 'Game\Bin\TS3W.exe'
New-Item -ItemType Directory -Force work\tools | Out-Null
go build -o work\tools\sims3-ui-hd.exe .
```

Use a new output filename for each patching command that writes an executable or package. Run a subcommand with `-h` to see its options.

## 4K executable fix

The 4K fix addresses a PNG decoding leak that can cause missing textures and crashes. It also keeps incomplete Store PNG downloads out of the thumbnail cache. Use the supported Steam Windows 1.67 executable as input.

```powershell
.\work\tools\sims3-ui-hd.exe build -input $inputExe -output work\TS3W-patched.exe -fix-4k
```

Add `-skip-intro` to skip the introductory movies and retain the normal loading screen. Add `-offline` to disable the game's WinINet sessions for online services and avoid waiting on them at exit. Steam manages its own connection. To add these options to a compatible executable that already has the 4K fix, use `patch-startup`.

Close the game and put the patched file in place of `TS3W.exe` under the original name. To restore the original executable, close the game and verify the integrity of the game files in Steam.

Use `-fix-featured-png` to build the Store thumbnail download fix separately.

## Standalone routing queue fix

To build just the routing queue fix, use the original Steam Windows executable as input.

```powershell
.\work\tools\sims3-ui-hd.exe patch-routing-queue -input $inputExe -output work\TS3W-routing.exe
```

## Interface layout packages

Rebuild the layout packages shipped with Setup from a matching Steam installation.

```powershell
.\work\tools\sims3-ui-hd.exe build-layout-profile -game $game -output work\layout
```

Use the package paths and priorities from the generated manifest. Pass the same `-ui-scale` to `build-layout-profile`, `build-native-profile` and `build-managed-profile` when building the components individually. Review the profile options with `-h`. To keep the in-game Store available, pass `-no-store=false` to `build-managed-profile`. To keep online services available, pass `-offline=false` to `build-native-profile`.

## HD textures

In WSL, use a Python 3.12 environment with CUDA-enabled PyTorch and install the dependencies in [requirements.txt](../ui-hd/requirements.txt). Set `weights` to your [IllustrationJaNai V3detail HAT-L archive](https://github.com/the-database/MangaJaNai/releases/tag/3.0.0).

```sh
game='/mnt/d/SteamLibrary/steamapps/common/The Sims 3'
weights='/path/to/IllustrationJaNai_V3detail.zip'
cache=work/Sims3UIHDCache
mkdir -p work/builds
python -m pip install -r ui-hd/requirements.txt
python ui-hd/resize.py --game "$game" --weights "$weights" --output "$cache/standalone/by-resource"
python ui-hd/package.py --game "$game" --textures "$cache/standalone/by-resource" --output work/builds/TS3-UI-HD-2x.package
```

The output contains ×2 PNGs. For a smaller batch, pass the same `--match` resource-name pattern to both commands.

## Install or remove manually built packages

With the game closed and the game's mod framework enabled, place the selected package files in `Electronic Arts/The Sims 3/Mods/Packages` under Windows Documents. Remove those files with the game closed to uninstall.

[No Store](../mods/no-store/README.md) is a separate optional package. Use the build for your effective UI and gameplay mods.

## Release a Windows installer

Run **Release builds** manually from the GitHub Actions tab and download the installer and checksum from the `sims3-ui-hd-windows-installer` artifact. CI builds the installer from the repository and the Qt toolchain without a Steam installation or texture cache. See the [release workflow](../.github/workflows/windows.yml).

Push a version tag such as `v1.2.3` to create a draft GitHub release with the verified `Sims3UIHD-Setup.exe` and its SHA-256 file. A tag such as `v1.2.3-rc.1` marks the draft as a prerelease. The draft can be reviewed and published from GitHub Releases.

Verify redistribution terms for the setup artwork, game-derived patch inputs and bundled third-party libraries before publishing. The bundle's [third-party notice](../installer/THIRD-PARTY.txt) identifies Qt and the upstream launcher. For Qt, provide the required license notices and access to the matching corresponding source for the distributed build. See [Qt's LGPL obligations](https://www.qt.io/development/open-source-lgpl-obligations).
