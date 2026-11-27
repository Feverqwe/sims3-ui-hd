# No Store for The Sims 3

No Store removes EA Store offers, notifications and purchase controls from the Steam 1.67.2.024037 game interface. It also hides the ad for The Sims 4 in the main menu. Installed worlds and items remain available through the normal catalogs and world picker.

## Build

Use Windows PowerShell. Set `$game` to the Steam installation, `$cecil` to `Mono.Cecil.dll`, and `$s3pi` to the extracted s3pi library directory. Run from the repository root and choose a new output filename.

```powershell
New-Item -ItemType Directory -Force work | Out-Null
.\mods\no-store\Build.ps1 -Game $game -Cecil $cecil -DBPFLibrary $s3pi `
    -Output work\TS3-No-Store.package
```

If another mod replaces the managed UI, pass the package that provides the effective UI assembly with `-UIOverride`. In an HD stack this may be a catalog or other managed override loaded after the layout package.

If another mod replaces the gameplay assembly, pass its winning package with `-GameplayOverride`. This applies to the HD HUD image source override when it supplies that assembly.

The Windows CLI can build No Store on its own or with the executable fixes. Use `-ui-override` for the effective UI package. Use the PowerShell builder above for `-GameplayOverride`. [Build the CLI](../../docs/development.md#build-the-cli)

```powershell
.\work\tools\sims3-ui-hd.exe build -no-store -game $game -cecil $cecil -dbpf-library $s3pi `
    -no-store-output work\TS3-No-Store.package
```

Install one No Store variant in the mod directory and give it higher resource priority than its source packages. Other core mods that replace either assembly require a compatible build.
