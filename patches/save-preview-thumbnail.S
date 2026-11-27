.intel_syntax noprefix
.text
.globl save_preview_dimensions

save_preview_dimensions:
    # Keep the generation record's original key and tier. Only its output
    # width and height may change after the stock size selector has run.
    .rept 4
    push DWORD PTR [esp+16]
    .endr
    call 0xd4eb30
    cmp DWORD PTR [esp+8], 2
    jne done
    mov edx, [esp+12]
    cmp DWORD PTR [edx-12], 0x6b6d837e
    je size
    cmp DWORD PTR [edx-12], 0xd84e7fc6
    jne done
size:
    mov ecx, [esp+16]
    cmp DWORD PTR [edx], 256
    jne done
    cmp DWORD PTR [ecx], 256
    jne done
    mov DWORD PTR [edx], 512
    mov DWORD PTR [ecx], 512
done:
    ret 16

.section .note.GNU-stack,"",@progbits
