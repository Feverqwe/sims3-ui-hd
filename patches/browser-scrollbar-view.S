.intel_syntax noprefix
.text
.ifdef UI_SCALE_150
    .include "browser-scale-150.inc"
.endif
.ifdef UI_SCALE_150
    .globl browser_scrollbar_view_150
browser_scrollbar_view_150:
.else
.globl _start
_start:
.endif
    # The original caller has already created the view and pushed its options.
    mov eax, [esp]
    .ifdef UI_SCALE_150
        cmp DWORD PTR [eax], browser_width
    .else
        cmp DWORD PTR [eax], 1912
    .endif
    jne open_view
    .ifdef UI_SCALE_150
        cmp DWORD PTR [eax+4], browser_height
    .else
        cmp DWORD PTR [eax+4], 1200
    .endif
    jne open_view
    cmp DWORD PTR [esp+0x10], 0x9ecc7c
    jne open_view

    push edx
    push ebx
    push ebp
    push OFFSET FLAT:webkit_name
    call DWORD PTR [0xf95108]
    test eax, eax
    jz ready
    mov ebx, eax
    mov ecx, [esi]
    lea eax, [ebx+0x121d0]
    cmp [ecx+0xc], eax
    jne ready
    push OFFSET FLAT:kernel_name
    call DWORD PTR [0xf95108]
    test eax, eax
    jz ready
    mov ebp, eax
    push OFFSET FLAT:protect_name
    push ebp
    call DWORD PTR [0xf95104]
    test eax, eax
    jz ready
    push eax
    push OFFSET FLAT:flush_name
    push ebp
    call DWORD PTR [0xf95104]
    pop ecx
    test eax, eax
    jz ready
    push eax
    push ecx
    push ebx
    call install
    add esp, 12
ready:
    pop ebp
    pop ebx
    pop edx
open_view:
    mov ecx, esi
    call edx
    mov eax, [edi+0x18]
    jmp 0x9efb29

webkit_name: .asciz "EAWebkit.dll"
kernel_name: .asciz "kernel32.dll"
protect_name: .asciz "VirtualProtect"
flush_name: .asciz "FlushInstructionCache"
install:
    .incbin "scrollbar.bin"
