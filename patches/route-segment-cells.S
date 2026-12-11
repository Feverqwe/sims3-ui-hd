.intel_syntax noprefix
.text

// The routing stack holds x0, z0, x1, z1. Within 2^24, scaling by 2^-8
// and truncating gives the same cell indices as stock. Keep stock's
// unsigned ordering so negative coordinates retain their original meaning.
segment_cells:
    movups xmm0, [esp + 0x60]
    mov edx, 0x7fffffff
    movd xmm1, edx
    pshufd xmm1, xmm1, 0
    pand xmm1, xmm0
    mov edx, 0x4b800000
    movd xmm2, edx
    pshufd xmm2, xmm2, 0
    pcmpgtd xmm1, xmm2
    pmovmskb edx, xmm1
    test edx, edx
    jnz stock

    movss xmm1, [eax + 0xbc]
    subss xmm1, [eax + 0xb4]
    addss xmm1, [0xfcc24c]       // 256.0f
    subss xmm1, [0x107a538]      // 1.0f
    movss xmm2, [0x108af84]      // 1/256
    mulss xmm1, xmm2
    cvttss2si edi, xmm1
    mov [esp + 0x4c], edi

    shufps xmm2, xmm2, 0
    mulps xmm0, xmm2
    cvttps2dq xmm0, xmm0
    movd eax, xmm0
    pshufd xmm1, xmm0, 0xaa
    movd edx, xmm1
    cmp eax, edx
    mov ecx, eax
    cmova eax, edx
    cmovb ecx, edx
    mov [esp + 0x14], eax
    mov [esp + 0x1c], ecx

    pshufd xmm1, xmm0, 0x55
    movd eax, xmm1
    pshufd xmm1, xmm0, 0xff
    movd edx, xmm1
    cmp eax, edx
    mov ecx, eax
    cmova ecx, edx
    cmovb eax, edx
    mov [esp + 0x20], ecx
    mov [esp + 0x24], eax
    .byte 0xe9
    .long 0x62790d - (HELPER + (. - segment_cells) + 4)

stock:
    movss xmm1, [eax + 0xb4]
    .byte 0xe9
    .long 0x627807 - (HELPER + (. - segment_cells) + 4)
