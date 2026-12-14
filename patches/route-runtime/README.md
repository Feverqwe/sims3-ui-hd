# Regional routing libraries

Setup's Go backend embeds the checked Windows x86 routing libraries in `internal/setup/routeassets`. The loader in `patches/route-admission.S` uses their installed DLL names.

Build the admission library in an x86 MSVC developer shell with the Windows SDK headers and libraries. Run these commands in this directory.

```powershell
cl /nologo /O2 /MT /W4 /WX /std:c11 /c primary-admission.c split-queue.c combined-scope.c
link /nologo /DLL /MACHINE:X86 /MANIFEST:NO /DEF:combined-scope.def /OUT:Sims3UIHDAdmission.dll primary-admission.obj split-queue.obj combined-scope.obj kernel32.lib
```

Build the neighbor collector with an i686 llvm-mingw toolchain.

```sh
i686-w64-mingw32-clang -O2 -msse2 -DSIMS3UIHD_LOCAL_OWN_PROJECTION -DSIMS3UIHD_LOCAL_OWN_APPEND -DSIMS3UIHD_LOCAL_OWN_LINK_WALK -shared -static -o Sims3UIHDRouteGatherNative.dll collector.c
```

Build the loader COFF object with Clang and an i686 Windows target.

```sh
clang --target=i686-w64-windows-gnu -c ../route-admission.S -o route-admission.obj
```

After verification, copy the DLLs to `internal/setup/routeassets` with the `.dll.bin` suffix and copy the COFF object to `installer/route-admission.obj`.
