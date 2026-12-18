# Reusable Qt setup window

Build this project with CMake 3.21 or later, a C++23 compiler and Qt 6.5 or
later with Widgets. Pass the backend executable and the JSON product manifest
to `Setup-UI` in that order. The backend can be implemented in any language that can
communicate over standard streams. See [the Sims 3 UI HD manifest](../setup.json)
for an example. The manifest and backend should come from a trusted package.

## Product manifest

### Paths and options

Set `product` to the display name. Each entry in `paths` describes a
directory input with an `id`, a `label` and a `browse` dialog title. Set
`inspectOnChange` to inspect again when the path changes. A `default` may
start with an environment variable such as `${LOCALAPPDATA}`. Packaged
Setup supplies `${SETUP_EXE_DIR}` for the directory containing the setup
EXE or app bundle. Mark a path `required` to prompt for a value when the
field is empty.

Each entry in `options` has an `id` and `label`. Use a boolean `default`
for a checkbox. For a dropdown, provide a string `default` and a `values`
array with string `value` and `label` pairs. Use `group` to start a titled
group and `requires` to enable an option only when the named preceding checkbox is
on. Set `backendId` to override the argument and settings key while keeping
`id` for dependencies.

For a localized dropdown default, map base language codes such as `en`
to dropdown values in `localeDefaults`. If you provide
`localeDefaultFiles`, the localized default applies only when those files
are available beside the manifest or the setup executable.

### Platforms and product variants

Use `platforms` overrides keyed by `windows` or `macos` at the top level, on
`displayResolution`, or on individual paths and options. Set `platform` on
a path or option to show it only on that system. Set `target` on an
option to show it only for the detected product variant. Use `targetLabels`
on a checkbox to vary its label by product variant.

### Display resolution

Set `displayResolution` with an argument `id`, an optional `label` and a
`fallback` in `WIDTHxHEIGHT` format or `auto`. Use `values` to add fixed
resolutions alongside detected display modes and `editable` to allow a
custom size. Set `automatic` to offer **Automatic** when the backend
accepts `auto`.

### Appearance, completion and updates

Use `artwork` and `icon` for the header image and window icon, with paths
relative to the manifest. Set
`completionUrl` and `completionAction` to offer a link after a successful
installation or configuration. Set `sessionLogDirectory` to an absolute
path for one log per run. It can contain environment variables in
`${NAME}` form.

An HTTPS `projectUrl` adds a footer link with label `projectLinkText`. With
`checkForUpdates` enabled, Setup also runs the backend's `check-update`
command. The command prints a newer release tag on stdout, or leaves stdout
empty if no update is available. Setup can open the release page for that tag.

## Backend commands

The window invokes the backend with `inspect` at startup and `install` on
request. Set `backendArgs` to prefix those commands (for example,
`["setup"]` to select a subcommand). Nonempty path inputs become `-ID PATH`
arguments. Set `detectTarget` for a product with multiple variants.
Its inspection must report a variant before setup will pass
`-target=VARIANT` to commands that change the installation.
Set `reconfigure` when the backend supports `configure` and
`remove`. Both `install` and `configure` also receive the display resolution
as `-ID WIDTHxHEIGHT` or `-ID auto`, enabled dropdowns as `-ID=VALUE`, and all checkbox
options for the selected target as `-ID=true` or `-ID=false`. A disabled checkbox sends false.

## Texture archives

Set `textureArchives` to offer import and export under **More actions**
and an export button after successful installation, configuration or
handoff. Both actions use a file picker and a progress dialog. The backend receives
`import-textures` or `export-textures` with `-cache PATH` when provided
and `-archive PATH`. For a product using `detectTarget`, import also
receives the current game path when provided.
Set `textureExportSelection` to choose archive contents before selecting the
export file. Setup calls `list-textures` with the current cache path. The
backend returns a `texture-groups` event with a `groups` array containing an
`id`, `label` and `prepared` flag for each available group. Prepared groups
are initially selected. Export receives the selected IDs in `-groups` as a
comma-separated list.

## Backend events and exit codes

Send one UTF-8 JSON object per line on stdout and diagnostics to stderr.

| Event `type` | Payload and behavior |
| --- | --- |
| `field` | `field` is a path ID and `path` is the value to display. An empty value clears the field. |
| `target` | During inspection, set `target` to the detected product variant. Send it before installed settings. |
| `ready` | During inspection, replace the ready message with `text`. Optional `settings.resolution` selects the default resolution for the selected target. |
| `step` | `text` describes the current work. The progress bar becomes indeterminate. |
| `progress` | `value` is measured progress for the current step, from 0 to 100. The next step restores the busy indicator. |
| `count` | `value` counts units processed in the current step. An optional positive `total` sets the progress bar and displays both counts. |
| `overall` | `value` is the number of completed stages out of `total` for the operation. This updates a separate progress bar. |
| `installed` | An optional `path` identifies the installed launcher. To offer Configure and Remove, enable `reconfigure` and send a nonempty `settings` object. Its `options` and `choices` objects supply checkbox and dropdown values by `backendId` if set, or by `id`. Its `resolution` supplies the display resolution. Optional `text` overrides the message during inspection. |
| `handoff` | Complete the operation, show the next steps in `text`, and offer to open the local folder at `path`. Offer **Export cache** if enabled. |
| `removed` | Removal succeeded. Returning to the start runs a fresh inspection. |
| `recovered` | The previous installation was restored. On successful exit, setup runs a fresh inspection. |
| `textures-transferred` | The archive operation succeeded. |
| `retry-resource` | `text` describes a recoverable download failure. A line containing `retry` on stdin retries the resource in the current operation. EOF requests a pause. |
| `error` | `text` describes the problem. An optional `field` identifies a path the user can correct. |
| `stopped` | Installation paused and may be retried. |

During install, configure or an archive operation, EOF on stdin requests a pause, including when the setup
window closes. Save resumable work before publishing the final installation.
On a clean pause, emit `stopped` and exit with code 2. Successful `install` and
`configure` commands usually emit `installed` and exit zero. Use `handoff`
when the next step is to transfer files and `recovered` after restoring a previous
installation. In both cases, exit zero. Successful `remove`,
`import-textures` and `export-textures` commands emit their corresponding
completion event and exit zero. Failed commands emit `error` and exit
nonzero. `inspect` can emit `installed` if the product is already installed.
