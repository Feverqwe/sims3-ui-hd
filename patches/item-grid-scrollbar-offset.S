.intel_syntax noprefix
.text
.globl _start
_start:
    pushfd
    push eax
    call 0xf94ca5
    test eax, eax
    jz finish
    mov eax, [esi+0x38]
    sub eax, 0x05820672
    and eax, 0xffffffef
    cmp eax, 1
    ja scale_existing
    cmp DWORD PTR [esi+0x274], 1
    jle scale_existing
    mov eax, ecx
    and eax, 3
    cmp eax, 2
    jne scale_existing
    # The smooth ItemGrid uses doubled pixel values. Truncate the
    # half-range in stock units before scaling the numerator.
    lea eax, [ecx-2]
    cvtsi2ss xmm2, eax
    jmp finish
scale_existing:
    addss xmm2, xmm2
finish:
    pop eax
    popfd
    addss xmm0, xmm2
    cvtsi2ss xmm2, ecx
    ret

.section .note.GNU-stack,"",@progbits
