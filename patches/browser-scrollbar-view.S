.intel_syntax noprefix
.text
.globl _start
_start:
    # The original caller has already created the view and pushed its options.
    mov eax, [esp]
    cmp DWORD PTR [eax], 1912
    jne open_view
    cmp DWORD PTR [eax+4], 1200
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
