.intel_syntax noprefix
.text
.globl _start
_start:
    push ecx
    push edx
    mov eax, [esi+0x38]
    sub eax, 0x05820672
    and eax, 0xffffffef
    cmp eax, 1
    ja stock_interpolation
    mov al, [esi+0x285]
    cmp al, 1
    je arrow
    cmp al, 6
    jne stock_interpolation
arrow:
    mov eax, [esi+0x274]
    cmp eax, 1
    jle stock_interpolation
    or eax, [esi+0x25c]
    or eax, [esi+0x260]
    test eax, 1
    jnz stock_interpolation
    call 0xf94ca5
    test eax, eax
    jz stock_interpolation

    # Interpolate between the same logical endpoints and truncate before scaling.
    movss xmm0, DWORD PTR [esp+0x20]
    mulss xmm0, DWORD PTR [half]
    cvttss2si eax, xmm0
    add eax, eax
    jmp result

stock_interpolation:
    cvttss2si eax, DWORD PTR [esp+0x20]
result:
    pop edx
    pop ecx
    jmp 0x53637a

.balign 4
half: .float 0.5
.section .note.GNU-stack,"",@progbits
