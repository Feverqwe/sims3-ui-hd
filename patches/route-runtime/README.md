# Regional routing libraries

The full Setup profile uses two Windows x86 libraries. Setup bundles the shared routing runtime and embeds the admission library in the backend. Follow the [Setup build guide](../../docs/development.md#build-the-routing-library) to build the shared runtime.

## Admission library

Build the admission library in an x86 MSVC developer shell with the Windows SDK headers and libraries. Run these commands in this directory.

```powershell
cl /nologo /O2 /MT /W4 /WX /std:c11 /c primary-admission.c split-queue.c combined-scope.c
link /nologo /DLL /MACHINE:X86 /MANIFEST:NO /DEF:combined-scope.def /OUT:Sims3UIHDAdmission.dll primary-admission.obj split-queue.obj combined-scope.obj kernel32.lib
```

## Standalone collector for workbench comparisons

Run this from the same directory with an i686 llvm-mingw toolchain when a workbench comparison needs the standalone collector.

```sh
i686-w64-mingw32-clang -O2 -msse2 -DSIMS3UIHD_LOCAL_OWN_PROJECTION -DSIMS3UIHD_LOCAL_OWN_APPEND -DSIMS3UIHD_LOCAL_OWN_LINK_WALK -shared -static -o Sims3UIHDRouteGatherNative.dll collector.c
```

## Loader object

Run this from the same directory with Clang.

```sh
clang --target=i686-w64-windows-gnu -c ../route-admission.S -o route-admission.obj
```

## Update the embedded inputs

After verifying both outputs, copy the admission DLL to [routeassets](../../internal/setup/routeassets) as `Sims3UIHDAdmission.dll.bin` and replace the bundled [loader object](../../installer/route-admission.obj). Rebuild the backend and verify the full Setup profile with both routing libraries.
