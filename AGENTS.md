# Sims 3 UI HD agent guide

Follow `project-local/AGENTS.md` when present. Use the [development guide](docs/development.md) for builds, checks and releases. Keep player instructions in the [README](README.md) and [Setup guide](installer/README.md).

## Stock compatibility

- Scale pixel sizes, offsets and thresholds in their original coordinate space. Preserve stock layout, wrapping, clipping and placement. Measure text to verify scale. Review text fit or adjust the interface for usability only on request.
- At ×2, double the physical dimensions of UI artwork, portraits, thumbnails and save previews. Preserve stock resource keys, request tiers, sources, padding, transparency, states, masks, framing, aspect ratio and normalized sampling. Use stock logical texture dimensions where geometry scales separately. Keep the original camera and framing when generating images.
- Preserve stock loading, cache hits and misses, publication and missing-image behavior. Temporary cache keys may encode physical resolution. Avoid new HD resource keys, extra lookups, substitutions, placeholders, retries, fallbacks, cache clearing, migration and forced regeneration.
- On a normal save, stock household and lot generators must write 512×512 Large previews under the original keys. The main menu must read existing 256×256 and new 512×512 previews with one stock Large request per slot and the original crop and masks. Check old reads separately from new writes and reads.
- Support the base game with any subset of optional products. Preserve product checks and resource priority. Confirm exact DLC keys in installed stock archives. Product references and shared delta archives alone are insufficient. Replace only matching installed stock archives.
- Preserve selected profile settings. Keep No Store, offline mode and intro skipping independently selectable. Keep the 4K executable fix, ×2 layout and HD texture packages independently buildable.

## Game performance optimizations

- Extend one shared performance implementation with one activation path in Setup. Treat each hook into the stock executable as an entry point. Plan each hook's code and data together so successive changes avoid patching the same path twice.
- Update the code that owns an existing path. Share logic where callers use the same contract and preserve behavior required by stock compatibility. Check callers before removing superseded branches and artifacts.
- Keep experiments and new diagnostics in the shared Windows x86 routing workbench. Verify release changes through the complete Setup profile. Compare the same scene after stock loading finishes, confirm equivalent route results, then measure with detailed tracing disabled.

## Fixes and verification

1. Trace the first calculation, binding or resource that differs from stock at the target scale. Before a batch fix, confirm the cause and correction on a representative stock input or retained capture. Fix shared consumers when callers use the same units and use those callers to find affected cases. Fix individual layouts or assets when they cause the defect. Group edits by observable behavior.
2. Start with a scan and reuse evidence from matching inputs. Stop at the scan if it leaves no candidates or unresolved inputs. If source selection, geometry, state, masking or crop is uncertain, replay the draw in isolation on native Windows x86. Use D3D9 readback when needed. One replay can cover equivalent inputs.
3. For image changes, follow the stock request and key through the doubled pixels to the final draw. Add a fixture only for a specific defect missing from existing checks. Check manually when replay cannot reproduce the behavior or when independent confirmation is needed. Launch the game or install a package only when authorized.
4. Batch minor edits for one focused check. Check earlier when the result informs the next decision. Repeat Windows x86 and x64 replays for observable changes, shared code or interfaces between processes. Run the full suite for shared changes with unbounded impact or on request. For instruction-only changes, run `git diff --check`.

## Workspace

- Reuse the WSL runner checkout, branch, build paths and caches. Use the configured `work/` directory for task outputs, verification scope and gaps. Keep `Sims3UIHD-Setup.exe` at its root and share its sibling `Sims3UIHDCache` with offline upscale jobs.
- Keep one current mod build. Use temporary comparison outputs and prune superseded products when active work and retained evidence no longer need them. Preserve reusable caches and read stock files from the installed game. Skip game copies, backups and migrations from previous versions during development.
- Create commits only on explicit request.
