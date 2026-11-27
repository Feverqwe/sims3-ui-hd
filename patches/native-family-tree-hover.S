.intel_syntax noprefix
.code32
.text
.global family_tree_hover_tint

family_tree_hover_tint:
    cmp al, 2
    mov eax, [esi + eax*4 + 0x20]
    jne .paint
    # The Family Tree icon has this value in its unselected hover color
    # at runtime. Its selected hover slot still has the authored color.
    cmp eax, 0x00000bfa
    cmove eax, [esi + 0x38]
.paint:
    push eax
    jmp 0x7e4edf

.section .selected_tint, "ax"
.global family_tree_selected_tint
# Replacement at 0x7e4ed1. Rejoin at the shared call after pushing the tint.
family_tree_selected_tint:
    and al, 0xf7
    mov eax, [esi + eax*4 + 0x30]
    push eax
    .byte 0xeb, 0x05
