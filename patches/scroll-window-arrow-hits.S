.intel_syntax noprefix
.text
.globl _start
_start:
    # Keep the existing MultiDrawable dispatcher and thumb alignment for other parts.
    cmp DWORD PTR [ecx], 0xfbe1f4
    jne 0xf94ab5
    mov edx, [esi+0x38]
    cmp edx, 0x05820673
    je standard_track
    sub edx, 0x05820682
    cmp edx, 1
    ja 0xf94a96
    mov eax, [esp+8]
    mov eax, [eax+4]
    cmp eax, 1
    je aligned_part
    cmp eax, 6
    jne 0xf94a96
    jmp aligned_part
standard_track:
    mov eax, [esp+8]
    mov eax, [eax+4]
    cmp eax, 4
    jne 0xf94a96
aligned_part:
    # Use the same sprite-density check as the thumb.
    push ecx
    mov ecx, [ecx+eax*4+0xc]
    xor edx, edx
    call 0xf94d40
    pop ecx
    cmp eax, 2
    je 0xf94fbc
    jmp 0xf94ab5
