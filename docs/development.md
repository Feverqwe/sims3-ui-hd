# The Sims 3 UI HD development guide

Build the portable Windows installer or rebuild individual components against a matching Steam installation. Run the build commands from the repository root. For installation and configuration, see the [Setup guide](../installer/README.md).

## Build Setup on Windows

Use the Go version in [go.mod](../go.mod) or later, CMake 3.21 or later, and a Qt 6.5 or later MinGW kit with Widgets. Put the kit's C++23 compiler, `mingw32-make.exe`, and `windres.exe` on PATH. Run from the project root with the Qt kit directory set in `QT_ROOT_DIR`.

```powershell
New-Item -ItemType Directory -Force work/scratch | Out-Null
go build -trimpath -o work/scratch/setup-backend.exe .
./installer/package.ps1 -Backend work/scratch/setup-backend.exe -QtRoot $env:QT_ROOT_DIR
```

The build writes `work/Sims3UIHD-Setup.exe` by default. Its sibling `work/Sims3UIHDCache` is the default cache. Use `-Output` to write the EXE elsewhere.

Release builds bundle the Windows x86 library for water routing and local planning during regional retries. To include it in a manual build, run the following command in WSL with the MinGW-w64 i686 Win32 compiler available. Pass `-WaterRouteDLL work/scratch/Sims3UIHDRoute.dll` to `package.ps1`.

```sh
GOOS=windows GOARCH=386 CGO_ENABLED=1 CC=i686-w64-mingw32-gcc-win32 \
  CGO_CFLAGS="-O2 -msse2 -DSIMS3UIHD_LOCAL_OWN_PROJECTION -DSIMS3UIHD_LOCAL_OWN_APPEND -DSIMS3UIHD_LOCAL_OWN_LINK_WALK" \
  go build -trimpath -tags routewaterlocal -buildmode=c-shared -ldflags="-s -w -extldflags=-static" \
  -o work/scratch/Sims3UIHDRoute.dll ./cmd/route-water
```

Use `-tags routewaterdebug` to enable `route.jsonl` beside the routing DLL.
For a diagnostic executable that logs the stock planner, add `-fix-performance -log-native-routes` to `build-native-profile` and pair the result with the diagnostic DLL. Look for route records with `engine` set to `stock`.

For a standalone executable that uses the routing DLL, pass `-fix-performance -water-route -local-route-loop` to `build-native-profile` and put the DLL beside the game executable.

For development, `backend.exe setup prepare-inference` prepares portable Python and the image-processing dependencies in the selected cache. `backend.exe setup prepare-model` verifies or downloads IllustrationJaNai to the same cache. Both commands accept `-cache`.

## Checks

Run the same Go checks as the release workflow.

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

Use a new output filename for each Go build command that writes a patched executable or package. Run a subcommand with `-h` to see its options.

## 4K executable fix

The 4K fix addresses a PNG decoding leak that can cause missing textures and crashes. It also keeps incomplete Store PNG downloads out of the thumbnail cache. Use the supported Steam Windows 1.67 executable as input.

```powershell
.\work\tools\sims3-ui-hd.exe build -input $inputExe -output work\TS3W-patched.exe -fix-4k
```

Add `-skip-intro` to skip the introductory movies and retain the normal loading screen. Add `-offline` to disable the game's WinINet sessions for online services and avoid waiting on them at exit. Steam manages its own connection. To add these options to a compatible executable that already has the 4K fix, use `patch-startup`.

Close the game and put the patched file in place of `TS3W.exe` under the original name. To restore the original executable, close the game and verify the integrity of the game files in Steam.

Use `-fix-featured-png` to build the Store thumbnail download fix separately.

## Native performance fixes

Setup enables the combined native performance fixes by default. The standalone queue command writes a separate executable from the original Steam Windows 1.67.2.024037 image or the UI HD build accepted by the command.

```powershell
.\work\tools\sims3-ui-hd.exe patch-routing-queue -input $inputExe -output work\TS3W-routing.exe
```

## Interface layout packages

Rebuild the layout packages shipped with Setup from a matching Steam installation.

```powershell
.\work\tools\sims3-ui-hd.exe build-layout-profile -game $game -output work\layout
```

Use the package paths and priorities from the generated manifest. Pass the same `-ui-scale` to `build-layout-profile`, `build-native-profile` and `build-managed-profile` when building the components individually. Both scales use the same HD artwork. Setup builds and installs the complete set.

## HD textures

In WSL, use Python 3.12 with CUDA-enabled PyTorch and install the dependencies in [requirements.txt](../ui-hd/requirements.txt). Set `weights` to your [IllustrationJaNai V3detail HAT-L archive](https://github.com/the-database/MangaJaNai/releases/tag/3.0.0).

```sh
game='/mnt/d/SteamLibrary/steamapps/common/The Sims 3'
weights='/path/to/IllustrationJaNai_V3detail.zip'
mkdir -p work/builds
python -m pip install -r ui-hd/requirements.txt
python ui-hd/resize.py --game "$game" --weights "$weights" --output work/Sims3UIHDCache/standalone/by-resource
python ui-hd/package.py --game "$game" --textures work/Sims3UIHDCache/standalone/by-resource --output work/builds/TS3-UI-HD-2x.package
```

The output contains ×2 PNGs. For a smaller batch, pass the same `--match` resource-name pattern to both commands.

## Install or remove manually built packages

With the game closed and the game's mod framework enabled, place the selected package files in `Electronic Arts/The Sims 3/Mods/Packages` under Windows Documents. Remove those files with the game closed to uninstall.

[No Store](../mods/no-store/README.md) is a separate optional package. Use the build for your effective UI and gameplay mods.

## Release a Windows installer

Run **Release builds** manually from the Actions tab to download a test build as a workflow artifact. CI builds the installer from the repository and the Qt toolchain. It needs no Steam installation or texture cache.

Push a version tag such as `v1.2.3` to create a draft GitHub release with the verified `Sims3UIHD-Setup.exe` and its SHA-256 file. A tag such as `v1.2.3-rc.1` marks the draft as a prerelease. The draft can be reviewed and published from GitHub Releases.

Verify redistribution terms for the setup artwork, game-derived patch inputs and bundled third-party libraries before publishing. The bundle's [third-party notice](../installer/THIRD-PARTY.txt) identifies Qt and the upstream launcher. For Qt, provide the required license notices and access to the matching corresponding source for the distributed build. See [Qt's LGPL obligations](https://www.qt.io/development/open-source-lgpl-obligations).
