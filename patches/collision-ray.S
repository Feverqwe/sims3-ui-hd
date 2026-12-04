/*
 * Keep the first vertex and the first barycentric calculation in SSE registers.
 * The three coordinates in xmm3 were already sign-extended by the edge setup.
 * The fourth lane is the first coordinate, as in the original [x,y,z,x].
 */
.section .origin,"ax",@progbits
.Lorigin:
    cvtdq2ps %xmm3, %xmm7
    shufps $0x24, %xmm7, %xmm7
    movl 0x14(%ebp), %ecx
    movaps (%ecx), %xmm2
    .byte 0xeb
    .byte 0x67e365 - (0x67e33c + (. - .Lorigin) + 1)
    .org 0x67e365 - 0x67e33c, 0xcc

/* The first vertex has already been converted. Preserve the compare flags. */
.section .convert,"ax",@progbits
    .byte 0x66, 0x66, 0x66, 0x90

.section .bary,"ax",@progbits
.Lbary:
    movss 0x107a538, %xmm5
    divss %xmm0, %xmm5
    movl 0x10(%ebp), %eax
    movaps (%eax), %xmm0
    subps %xmm7, %xmm0
    movaps %xmm0, %xmm1
    mulps %xmm3, %xmm1
    movaps %xmm1, %xmm3
    shufps $2, %xmm1, %xmm3
    movaps %xmm1, %xmm7
    shufps $1, %xmm1, %xmm7
    addps %xmm7, %xmm3
    movss 0xfefa74, %xmm7
    addps %xmm1, %xmm3
    movaps %xmm3, %xmm1
    shufps $0, %xmm3, %xmm1
    shufps $0, %xmm5, %xmm5
    mulps %xmm5, %xmm1
    shufps $0, %xmm7, %xmm7

    /* Match the order and operand positions of both original comparisons. */
    comiss %xmm1, %xmm7
    movaps %xmm1, 0x30(%esp)
    .byte 0x0f, 0x87
    .long 0x67e5a5 - (0x67e3e4 + (. - .Lbary) + 4)
    movss 0xfefda4, %xmm3
    shufps $0, %xmm3, %xmm3
    movaps %xmm3, 0x40(%esp)
    comiss %xmm3, %xmm1
    .byte 0x0f, 0x87
    .long 0x67e5a5 - (0x67e3e4 + (. - .Lbary) + 4)
    .byte 0xeb
    .byte 0x67e4a9 - (0x67e3e4 + (. - .Lbary) + 1)
    .org 0x67e4a9 - 0x67e3e4, 0xcc
