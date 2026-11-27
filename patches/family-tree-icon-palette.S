.intel_syntax noprefix
.text
.globl family_tree_icon_palette

family_tree_icon_palette:
    cmp DWORD PTR [ecx+0x38], 0xef984410
    jne paint
    mov eax, [ecx+0x204]
    test eax, eax
    je paint
    cmp DWORD PTR [eax], 0xfbe1f4
    jne paint
    mov eax, [eax+0x10]
    test eax, eax
    je paint
    cmp DWORD PTR [eax], 0x101c0d8
    jne paint
    # The two authored hover slots share a color. Restore the ordinary slot
    # when its alpha has been cleared and the selected slot is still opaque.
    cmp BYTE PTR [eax+0x2b], 0
    jne paint
    mov edx, [eax+0x38]
    test edx, 0xff000000
    jz paint
    mov [eax+0x28], edx
paint:
    sub esp, 0x10
    push esi
    mov esi, ecx
    jmp 0x7e4ab6

.section .note.GNU-stack,"",@progbits
