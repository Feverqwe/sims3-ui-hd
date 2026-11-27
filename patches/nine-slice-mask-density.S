.intel_syntax noprefix
.code32
.text
.globl logical_extent
.globl physical_sample
.globl frame_mode
.globl glow_mode

/* Mode 0x102 requests the stock nine-slice mapping
 * in half-resolution logical coordinates for an even-sized bitmap.
 */
logical_extent:
    mov ebp, [edi + 0x54]
    mov ecx, [eax]
    mov ebx, [eax + 4]
    mov DWORD PTR [esp + 0x18], 0
    cmp ebp, 0x102
    jne dispatch
    mov ebp, 2
    mov eax, ecx
    or eax, ebx
    test eax, 1
    jnz dispatch
    cmp ecx, 2
    jl dispatch
    cmp ebx, 2
    jl dispatch
    shr ecx, 1
    shr ebx, 1
    mov DWORD PTR [esp + 0x18], 1
dispatch:
    jmp 0x53df45

physical_sample:
    cmp DWORD PTR [esp + 0x18], 0
    je stock_sample
    shl DWORD PTR [esp + 0x10], 1
    shl DWORD PTR [esp + 0x14], 1
stock_sample:
    mov ecx, [edi + 0x78]
    mov edx, [ecx]
    jmp 0x53e16f

frame_mode:
    mov ecx, [esi + 0x54]
    cmp ecx, 0x102
    jne frame_dispatch
    mov ecx, 2
frame_dispatch:
    add ecx, -1
    jmp 0x53db93

glow_mode:
    mov eax, [esi + 0x54]
    cmp eax, 0x102
    jne glow_dispatch
    mov eax, 2
glow_dispatch:
    add eax, -1
    jmp 0x53dda7
