.intel_syntax noprefix
.text
.globl _start
_start:
    push eax
    cmp DWORD PTR [esi+0x38], scrollbar_control
    jne stock_elapsed
    cmp DWORD PTR [esi+0x274], pixel_step
    jne stock_elapsed
    mov eax, [esi+0x2c]
    test eax, eax
    jz stock_elapsed
    cmp DWORD PTR [eax+0x38], table_control
    jne stock_elapsed
    call 0xf94ca5
    test eax, eax
    jz stock_elapsed

    # Keep the original repeat threshold in logical pixels, even at a float boundary.
    fmul DWORD PTR [half]
    fst DWORD PTR [esp+0x14]
    cvttss2si eax, DWORD PTR [esp+0x14]
    add eax, eax
    mov [esp+0x14], eax
    fild DWORD PTR [esp+0x14]
    fstp DWORD PTR [esp+0x14]
    jmp elapsed

stock_elapsed:
    fst DWORD PTR [esp+0x14]
elapsed:
    pop eax
    fld1
    jmp 0x536236

.balign 4
half: .float 0.5
.section .note.GNU-stack,"",@progbits
