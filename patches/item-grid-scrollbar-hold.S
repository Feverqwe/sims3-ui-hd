.intel_syntax noprefix
.text
.globl _start
_start:
    push eax
    push ecx
    push edx
    mov eax, [esi+0x38]
    sub eax, 0x05820672
    and eax, 0xffffffef
    cmp eax, 1
    ja stock_elapsed
    mov eax, [esi+0x274]
    cmp eax, 1
    jle stock_elapsed
    test eax, 1
    jnz stock_elapsed
    call 0xf94ca5
    test eax, eax
    jz stock_elapsed

    # Preserve stock elapsed thresholds and integer steps before doubling pixels.
    fmul DWORD PTR [half]
    fstp DWORD PTR [esp+0x1c]
    cvttss2si eax, DWORD PTR [esp+0x1c]
    add eax, eax
    mov [esp+0x1c], eax
    fild DWORD PTR [esp+0x1c]
stock_elapsed:
    fst DWORD PTR [esp+0x1c]
    pop edx
    pop ecx
    pop eax
    fld1
    jmp 0x536236

.balign 4
half: .float 0.5
.section .note.GNU-stack,"",@progbits
