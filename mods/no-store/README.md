# No Store for The Sims 3

No Store removes EA Store offers, notifications and purchase controls from the Steam 1.67.2.024037 game interface. It also hides the ad for The Sims 4 in the main menu. Installed worlds and items remain available through the normal catalogs and world picker.

## Build with Windows PowerShell

Set `$game` to the Steam installation, `$cecil` to `Mono.Cecil.dll`, and `$s3pi` to the extracted s3pi library directory. Run from the repository root and choose a new output filename.

```powershell
New-Item -ItemType Directory -Force work | Out-Null
.\mods\no-store\Build.ps1 -Game $game -Cecil $cecil -DBPFLibrary $s3pi `
    -Output work\TS3-No-Store.package
```

If another mod replaces the UI or gameplay assembly, pass the package that wins resource priority for that assembly. Use `-UIOverride` for `UI.dll` and `-GameplayOverride` for `GameplaySystems.dll`. Supply both if your mod stack overrides both assemblies.

## Build with the Windows CLI

After [building the CLI](../../docs/development.md#build-the-cli), use the same path variables and a new output filename. The CLI can build No Store on its own or with executable fixes. Use `-ui-override` if another package supplies the effective UI assembly. If another package supplies the effective gameplay assembly, use the Windows PowerShell builder with `-GameplayOverride`.

```powershell
.\work\tools\sims3-ui-hd.exe build -no-store -game $game -cecil $cecil -dbpf-library $s3pi `
    -no-store-output work\TS3-No-Store.package
```

## Install

Install one No Store variant in the game’s `Mods/Packages` folder and give it higher resource priority than its source packages. Other core mods that replace either assembly require a compatible build.
