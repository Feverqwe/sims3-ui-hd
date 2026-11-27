# Shared hooks for the native WinScrollbar fixture and the Steam executable.
# stock_code is the base of the original .text code in the caller.

.macro measure_sprite name, callee, argument, scrollbar, part, resume
\name:
    lea \argument, [esp+0x20]
    push \argument
    call \callee
    test al, al
    jz .Lresume\@
    push eax
    mov ecx, [\scrollbar+0x204]
    mov edx, \part
    call scale_scrollbar_measurement
    pop eax
.Lresume\@:
    jmp stock_code + (\resume - 0x401000)
.endm

measure_sprite measure_horizontal_sprite, eax, edx, edi, esi, 0x5366d1
measure_sprite measure_vertical_sprite, edx, eax, edi, esi, 0x536769
measure_sprite measure_layout_sprite, edx, eax, esi, edi, 0x536f67

scale_scrollbar_measurement:
    cmp DWORD PTR [ecx], 0xfbe1f4
    jne .Lmeasurement_done
    mov ecx, [ecx+edx*4+0xc]
    xor edx, edx  # Native scrollbar measurement selects state zero.
    call scrollbar_sprite_density
    cmp eax, 2
    jne .Lmeasurement_done
    movq xmm0, [esp+0x20]
    addps xmm0, xmm0
    movq [esp+0x20], xmm0
.Lmeasurement_done:
    ret

scaled_scrollbar_thumb:
    mov eax, [esi+0x204]
    cmp DWORD PTR [eax], 0xfbe1f4
    jne .Lunscaled_thumb
    mov eax, [eax+0x18]
    test eax, eax
    jz .Lunscaled_thumb
    cmp DWORD PTR [eax], 0xfbf7e0
    jne .Lunscaled_thumb
    cmp DWORD PTR [eax+0x68], 0x40000000
    jne .Lunscaled_thumb
    cmp DWORD PTR [eax+0x6c], 0x40000000
    jne .Lunscaled_thumb
    mov eax, [eax+0x10]
    ret
.Lunscaled_thumb:
    xor eax, eax
    ret

.macro offset_scaled_sprite name, resume
\name:
    call scale_scrollbar_offset
    jmp stock_code + (\resume - 0x401000)
.endm
offset_scaled_sprite offset_horizontal_sprite, 0x5373f5
offset_scaled_sprite offset_vertical_sprite, 0x53747d

scale_scrollbar_offset:
    pushfd
    push eax
    call scaled_scrollbar_thumb
    test eax, eax
    jz .Loffset_done
    addss xmm2, xmm2
.Loffset_done:
    pop eax
    popfd
    addss xmm0, xmm2
    cvtsi2ss xmm2, ecx
    ret

.macro minimum_scaled_sprite name, resume
\name:
    call scale_scrollbar_minimum
    jmp stock_code + (\resume - 0x401000)
.endm
minimum_scaled_sprite minimum_horizontal_sprite, 0x5373b6
minimum_scaled_sprite minimum_vertical_sprite, 0x53743e

scale_scrollbar_minimum:
    cvtsi2ss xmm0, DWORD PTR [esi+0x27c]
    pushfd
    cmp DWORD PTR [esi+0x27c], 8
    jne .Lminimum_done
    push eax
    call scaled_scrollbar_thumb
    test eax, eax
    jz .Lminimum_unscaled
    addss xmm0, xmm0
.Lminimum_unscaled:
    pop eax
.Lminimum_done:
    popfd
    ret

.include "../patches/scrollbar-sprite-density.inc"
.set select_scrollbar_sprite, stock_code + (0x53d9b0 - 0x401000)

.ifdef ALIGN_THUMB_HITS
.macro align_thumb_origin offset
    cvttss2si eax, DWORD PTR [ecx+\offset]
    test al, 1
    jz .Laligned\@
    cdq
    or edx, 1
    add [ebx+\offset], edx
.Laligned\@:
.endm

.ifdef PACK_SCROLLBAR_HOOKS
.section .scrollbar_hit,"ax"
.endif
hit_scrollbar_thumb:
    cmp DWORD PTR [ecx], 0xfbe1f4
    jne .Ldispatch_hit
    mov eax, [esp+8]
    cmp DWORD PTR [eax+4], 3
    jne .Ldispatch_hit
    push ecx
    mov ecx, [ecx+0x18]
    xor edx, edx
    call scrollbar_sprite_density
    pop ecx
    cmp eax, 2
    je .Lalign_hit
.Ldispatch_hit:
    mov edx, [ecx]
    call DWORD PTR [edx+0x14]
    jmp stock_code + (0x536b5a - 0x401000)

.ifdef PACK_SCROLLBAR_HOOKS
.section .scrollbar_hit_align,"ax"
.endif
.Lalign_hit:
    # MultiDrawable subtracts the truncated part origin before the child
    # checks either its rectangular extent or its bitmap mask.
    # Move the pointer by trunc(origin) - 2 * trunc(origin / 2) before that subtraction.
    push ecx
    mov ecx, [esp+4]
    align_thumb_origin 0
    align_thumb_origin 4
    pop ecx
    jmp .Ldispatch_hit
.endif
