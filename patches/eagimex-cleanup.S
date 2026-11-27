.intel_syntax noprefix
.code32
.text
.global _start

# Keep a separate row-table slot because the 64-bit pixel conversion
# repurposes the original row-table local as its row counter.
_start:
    push ebp
    mov ebp, esp
    mov eax, [ebp+0x10]
    sub esp, 0x10
    xor ecx, ecx
    mov [ebp-0x8], ecx
    mov [ebp-0x10], ecx
    jmp 0x4171d9

.org 0x30, 0xcc
save_rows:
    mov edi, eax
    test edi, edi
    mov [ebp-0x4], edi
    mov [ebp-0x10], edi
    jmp 0x417206

.org 0x50, 0xcc
decode_error:
    push dword ptr [ebp-0x8]
    call 0x4461a0
    push dword ptr [ebp-0x10]
    call 0x4461a0
    pop edi
    pop esi
    xor eax, eax
    pop ebx
    mov esp, ebp
    pop ebp
    ret
