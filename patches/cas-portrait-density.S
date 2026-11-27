.intel_syntax noprefix
.text
.globl cas_portrait_width, cas_portrait_height

# Only the two fixed-axis size calculations use the logical portrait size.
# The image object, source UVs, texture, and mask stay shared and unchanged.
.macro portrait_dimension image, output, offset
    cvtsi2ss \output, DWORD PTR [\image+\offset]
    pushfd
    cmp DWORD PTR [esi+0x14], 0x103
    jne 1f
    cmp DWORD PTR [\image+0x1c], 512
    jne 1f
    cmp DWORD PTR [\image+0x20], 512
    jne 1f
    cmp DWORD PTR [esi+0x28], 0
    je 1f
    push eax
    mov eax, 128
    cvtsi2ss \output, eax
    pop eax
1:
    popfd
.endm

cas_portrait_width:
    portrait_dimension ecx, xmm4, 0x1c
    jmp 0x531cc2
.org 0x40, 0x90
cas_portrait_height:
    portrait_dimension edx, xmm2, 0x20
    jmp 0x531d15
