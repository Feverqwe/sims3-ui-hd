.intel_syntax noprefix
.code32
.text
.globl measure_hud_button
# Apply the authored 2x scale to fixed-axis standard pushbutton measurements.
# The existing checkbox hook still handles every button afterwards.
measure_hud_button:
    test al, al
    jz previous
    cmp DWORD PTR [esi+0x258], 1
    jne previous
    cmp DWORD PTR [esi+0x25c], 6
    jne previous
    push ecx
    mov ecx, [esi+0x204]
    cmp DWORD PTR [ecx], 0xfbf7e0
    jne skip
    cmp DWORD PTR [ecx+0x54], 1
    je check_scale
    cmp DWORD PTR [ecx+0x54], 4
    jne skip
check_scale:
    cmp DWORD PTR [ecx+0x68], 0x40000000
    jne skip
    cmp DWORD PTR [ecx+0x6c], 0x40000000
    jne skip
    pop ecx
    movq xmm0, [esp+0x10]
    addps xmm0, xmm0
    movq [esp+0x10], xmm0
    jmp previous
skip:
    pop ecx
previous:
    jmp 0xf94e10
