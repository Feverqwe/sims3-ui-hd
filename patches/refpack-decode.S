.intel_syntax noprefix
.macro target opcode, dest, base, start
    .byte \opcode
    .long \dest - (\base + (. - \start) + 4)
.endm
.macro below dest, base, start
    .byte 0x0f,0x82
    .long \dest - (\base + (. - \start) + 4)
.endm
.macro equal dest, base, start
    .byte 0x0f,0x84
    .long \dest - (\base + (. - \start) + 4)
.endm

/* Both copy loops have already validated the output bounds and distance. */
.section .matches,"ax",@progbits
.Lmatches:
.macro wide_match source, count, fallback
    cmp \count, 16
    below \fallback, 0x12be048, .Lmatches
    mov eax, esi
    sub eax, \source
    cmp eax, 16
    jb .Loverlap\@
.Lmatch_loop\@:
    movdqu xmm0, [\source]
    movdqu [esi], xmm0
    add \source, 16
    add esi, 16
    sub \count, 16
    cmp \count, 16
    jae .Lmatch_loop\@
    test \count, \count
    equal 0x4eb703, 0x12be048, .Lmatches
    target 0xe9, \fallback, 0x12be048, .Lmatches
.Loverlap\@:
    cmp eax, 1
    jne .Lscalar\@
    movzx eax, byte ptr [\source]
    push ecx
    mov ecx, \count
    target 0xe8, 0x12be1b2, 0x12be048, .Lmatches
    mov \count, ecx
    pop ecx
    lea \source, [esi-1]
    test \count, \count
    equal 0x4eb703, 0x12be048, .Lmatches
.Lscalar\@:
    target 0xe9, \fallback, 0x12be048, .Lmatches
.endm
medium_vector:
    wide_match edx, edi, 0x12be100
.org 0x58,0xcc
long_vector:
    wide_match edi, ebp, 0x12be180

/* Literal commands produce a multiple of four bytes. Positive overlap
 * within a chunk must preserve the byte-loop result. */
.section .literals,"ax",@progbits
.Lcopy:
    mov eax, esi
    sub eax, ecx
    cmp eax, 4
    jb .Lbyte
    cmp eax, 16
    jb .Ldword_guard
    cmp edx, 16
    jb .Ldword_guard
.Lwide:
    movdqu xmm0, [ecx]
    movdqu [esi], xmm0
    add ecx, 16
    add esi, 16
    sub edx, 16
    cmp edx, 16
    jae .Lwide
.Ldword_guard:
    test edx, edx
    jz .Ldone
.Ldword:
    mov eax, [ecx]
    mov [esi], eax
    add ecx, 4
    add esi, 4
    sub edx, 4
    jnz .Ldword
.Ldone:
    target 0xe9, 0x4eb703, 0x12be134, .Lcopy
.Lbyte:
    mov al, [ecx]
    mov [esi], al
    inc ecx
    inc esi
    dec edx
    jne .Lbyte
    jmp .Ldone

/* At distance one all future bytes read by the stock copy are equal to
 * the first source byte. Write complete 16-byte chunks and leave the
 * last partial chunk to the original helper. */
.section .repeat,"ax",@progbits
    imul eax, eax, 0x01010101
    movd xmm0, eax
    pshufd xmm0, xmm0, 0
.Lrepeat:
    movdqu [esi], xmm0
    add esi, 16
    sub ecx, 16
    cmp ecx, 16
    jae .Lrepeat
    ret
