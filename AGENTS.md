# Sims 3 UI HD agent guide

Use the [development guide](docs/development.md) for Windows builds, releases and standalone components. The [README](README.md) introduces the mod to players. The current release targets Steam Windows 1.67.2.024037.

## Working rules

### Stock compatibility

- Limit UI upscaling to physical resolution and proportional geometry. Scale pixel-based sizes, offsets, and thresholds in their original coordinate space. Preserve stock layout and behavior, including the rules for wrapping, clipping, and placement. Use text measurements only to check scaling. Review whether text fits or change the interface for usability only when explicitly requested.
- Double the physical dimensions of UI artwork, portraits, thumbnails, and saved-game previews at ×2. Preserve stock image keys, request tiers, sources, padding, transparency, states, masks, framing, aspect ratio, and normalized sampling. Use stock logical texture dimensions where layout geometry scales separately. For generated images, double resolution at generation time while preserving the camera and framing.
- Preserve stock loading, caching, publication, and missing-image behavior, including the cache-miss path and saved-game compatibility. Temporary cache keys may be versioned for physical resolution changes. Avoid new HD resource keys, extra lookups, substitutions, placeholders, retries, fallbacks, cache clearing, migration, and forced regeneration.
- On a normal save, the stock household and lot generators must write Large previews at 512×512 under the original keys. The main menu must display existing 256×256 and new 512×512 previews with one stock Large request per slot and the original crop and masks. Verify reading the older preview and writing and reading the new one separately.
- Support the base game and any subset of optional products. Preserve product availability checks and resource priority. Select DLC artwork using actual installed archives and exact keys. Product references or shared delta archives alone are insufficient. Apply replacements only to matching installed stock archives.
- Keep No Store, offline mode, and intro skipping available as separately requested features. Preserve the agreed settings for the profile being built. Keep the 4K executable fix, ×2 layout, and HD texture packages independently buildable.

### Fixes and evidence

- Trace a discrepancy to the first calculation, binding, or resource that departs from stock at the intended scale. Before a batch correction, confirm the cause and proposed fix on a representative stock archive input or retained capture. Fix shared consumers when their callers use the same units and derive the affected cases from those callers. Apply corrections to individual assets or layouts when the defect originates there. Group changes by observable behavior.
- Choose a check based on the fix or acceptance decision it must resolve. Reuse reports and stock replay results whose inputs match. Start with scans to select affected cases. A scan with no candidates or unresolved inputs is sufficient for that scope. Use an isolated native x86 replay at the draw boundary, including D3D9 readback when needed, if source selection, geometry, state, masking or crop remains unverified. Reuse one replay for equivalent inputs. Use the full suite for an unbounded shared change or when requested.
- Batch related minor edits and run one focused check for the batch. Run a targeted check sooner when its result is needed for the next implementation decision. Reserve repeated Windows x86 and x64 replays for changes to observable behavior, shared code paths, or the boundary between the two processes. For routing changes, establish equivalence before running performance comparisons.
- Use one shared Windows x86 routing workbench. Add new cases and diagnostic modes to that workbench. For release comparisons, prepare the scene the same way for both profiles, including stock load completion, verify the observable route results, then measure without detailed tracing.
- Verify changed image routes from the stock request and key through the doubled physical pixels and the final draw. Add a fixture only for a specific defect or regression that existing checks miss. Use manual checks when the workbench cannot reproduce the behavior or independent confirmation is required. Launch the game or install a package only when authorized for the task. For instruction-only edits, run `git diff --check`.

### Workspace and documentation

- Reuse the existing WSL runner checkout, branch, build paths and caches. Use purpose-specific directories under `work/`, keep the portable installer at `work/Sims3UIHD-Setup.exe`, and share its sibling `work/Sims3UIHDCache` with offline upscale jobs.
- Maintain one current mod build. Use temporary outputs for comparisons and remove superseded products when the build, active jobs and retained evidence no longer depend on them. Preserve reusable caches. Read stock files from the existing installation. Skip game copies, backups and previous-version migrations during development. Create commits only when explicitly requested.
- Keep user instructions in the README. Record verification scope and gaps under `work/`. When `.agent/README.md` is present, use it to find local runner notes and archived verification evidence.
