.intel_syntax noprefix
.text
.ifdef UI_SCALE_150
    .include "browser-scale-150.inc"
.endif
.ifdef UI_SCALE_150
# Project the three stock spans onto five rows. The center row is shared
# across directions, keeping equivalent arrows centered on the same pixels.
.macro arrow_span center
    cmp eax, 2
    jb .Ltip\@
    je .Lmiddle\@
    lea edx, [\center-4]
    lea ecx, [\center+3]
    jmp .Lspan_end\@
.Lmiddle\@:
    lea edx, [\center-2]
    lea ecx, [\center+2]
    jmp .Lspan_end\@
.Ltip\@:
    lea edx, [\center-1]
    mov ecx, \center
.Lspan_end\@:
.endm
.equ browser_arrow_rows, 5
.else
.equ browser_arrow_rows, 6
.endif
.globl browser_scrollbar_arrow
browser_scrollbar_arrow:
    # Call replaces the native fallback's final argument setup and dispatch.
    # The original direction and color are already on the stack.
    push edi
    mov edi, [esp+4]
    sub edi, 0x5e816
    push eax
    lea eax, [edi+0x18a0]
    cmp edx, eax
    pop eax
    jne stock
    .ifdef UI_SCALE_150
    cmp DWORD PTR [edi+0x371558], browser_scrollbar_marker
    .else
        cmp DWORD PTR [edi+0x371558], 10
    .endif
    jne stock

    push ebp
    mov ebp, esp
    push ebx
    push esi
    push ecx
    xor eax, eax
    test BYTE PTR [ebp+12], 5
    jz vertical

    # Left and right arrows use the backend's vertical span primitive.
    .ifndef UI_SCALE_150
        dec esi
    .endif
    cmp BYTE PTR [ebp+12], 1
    jne horizontal_step
    inc ebx
horizontal_step:
    add edi, 0x6660
horizontal_span:
    .ifdef UI_SCALE_150
        arrow_span esi
    .else
        mov edx, eax
        and edx, -2
        lea ecx, [esi+edx+1]
        neg edx
        add edx, esi
    .endif
    push eax
    push DWORD PTR [ebp+16]
    push ecx
    push edx
    push ebx
    push DWORD PTR [ebp-12]
    call edi
    add esp, 20
    pop eax
    cmp BYTE PTR [ebp+12], 1
    jne right_step
    inc ebx
    jmp horizontal_next
right_step:
    dec ebx
horizontal_next:
    inc eax
    cmp eax, browser_arrow_rows
    jb horizontal_span
    jmp done

vertical:
    # Up and down arrows use the backend's horizontal span primitive.
    .ifndef UI_SCALE_150
        dec ebx
    .endif
    cmp BYTE PTR [ebp+12], 2
    jne vertical_step
    inc esi
vertical_step:
    add edi, 0x6440
vertical_span:
    .ifdef UI_SCALE_150
        arrow_span ebx
    .else
        mov edx, eax
        and edx, -2
        lea ecx, [ebx+edx+1]
        neg edx
        add edx, ebx
    .endif
    push eax
    push DWORD PTR [ebp+16]
    push esi
    push ecx
    push edx
    push DWORD PTR [ebp-12]
    call edi
    add esp, 20
    pop eax
    cmp BYTE PTR [ebp+12], 2
    jne down_step
    inc esi
    jmp vertical_next
down_step:
    dec esi
vertical_next:
    inc eax
    cmp eax, browser_arrow_rows
    jb vertical_span
done:
    add esp, 4
    pop esi
    pop ebx
    pop ebp
    pop edi
    ret 8

stock:
    pop edi
    push DWORD PTR [esp+8]
    push DWORD PTR [esp+8]
    push 3
    push esi
    push ebx
    push ecx
    mov ecx, eax
    call edx
    ret 8
