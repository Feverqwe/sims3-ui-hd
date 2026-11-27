.intel_syntax noprefix
.text
.globl preserve_layout_image_group

preserve_layout_image_group:
    # The stock callback defaults authored resource keys to group zero.
    # Keep the explicit HD group on PNG aliases emitted by the UI builders.
    pushfd
    cmp ecx, 0x2f7d0004
    jne default_group
    cmp edx, 0x41544c32
    je done
default_group:
    mov DWORD PTR [esp+0x14], 0
done:
    popfd
    jmp 0x7e8c32

.section .note.GNU-stack,"",@progbits
