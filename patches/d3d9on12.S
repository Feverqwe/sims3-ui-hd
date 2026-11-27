.intel_syntax noprefix
.code32

# Steam 1.67 x86 import slots.
.equ GetProcAddress, 0x00f95104
.equ GetModuleHandleA, 0x00f95108
.equ Direct3DCreate9, 0x00f95a58

# Replacement for the game's stdcall Direct3DCreate9 import thunk.
.global create_d3d9
create_d3d9:
    # The runtime is already loaded through the EXE import table.
    call get_runtime
    .asciz "d3d9.dll"
get_runtime:
    call DWORD PTR [GetModuleHandleA]
    test eax, eax
    jz stock
    call get_export
    .asciz "Direct3DCreate9On12"
get_export:
    push eax
    call DWORD PTR [GetProcAddress]
    test eax, eax
    jz stock

    # One x86 D3D9ON12_ARGS entry. Let the runtime choose the adapter's
    # device and queue, and enable translation for all active adapters.
    sub esp, 24
    xor ecx, ecx
    mov DWORD PTR [esp], 1
    mov DWORD PTR [esp + 4], ecx
    mov DWORD PTR [esp + 8], ecx
    mov DWORD PTR [esp + 12], ecx
    mov DWORD PTR [esp + 16], ecx
    mov DWORD PTR [esp + 20], ecx
    mov edx, esp
    push 1
    push edx
    push DWORD PTR [esp + 36]
    call eax
    add esp, 24
    test eax, eax
    jz stock
    ret 4

stock:
    jmp DWORD PTR [Direct3DCreate9]
