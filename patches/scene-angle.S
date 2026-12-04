.text
.intel_syntax noprefix
// Keep the two original FPATAN operations and the sign-bit clamp.
    push ecx
    mov ecx, [esp + 12]
    movss xmm2, [esp + 8]
    fld dword ptr [ecx + 8]
    movss xmm0, [ecx + 4]
    xorps xmm1, xmm1
    subss xmm0, xmm2
    movd eax, xmm0
    cdq
    not edx
    and eax, edx
    mov [esp], eax
    mov dword ptr [esp + 8], 0
    fld dword ptr [esp]
    movss xmm0, [ecx]
    fld st(1)
    subss xmm0, xmm2
    fpatan
    movd eax, xmm0
    cdq
    not edx
    and eax, edx
    mov [esp + 12], eax
    fld dword ptr [esp + 12]
    fxch st(1)
    fxch st(2)
    fpatan
