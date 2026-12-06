.intel_syntax noprefix
.code32
.text
.include "ui-geometry-scale.inc"

.globl scale_scrollbar_measurement_150
scale_scrollbar_measurement_150:
    cmp DWORD PTR [ecx], 0xfbe1f4
    jne measurement_done
    mov ecx, [ecx+edx*4+0xc]
    xor edx, edx
    call scrollbar_sprite_density
    cmp eax, 2
    jne measurement_done
    movq xmm0, [esp+0x20]
    mulps xmm0, XMMWORD PTR [ui_geometry_scale]
    movq [esp+0x20], xmm0
measurement_done:
    ret

# Preserve the authored code paths that use stock pixel minima and offsets.
# Layout-authored minima already carry the chosen scale.
scaled_scrollbar_thumb_150:
    mov eax, [esi+0x204]
    cmp DWORD PTR [eax], 0xfbe1f4
    jne unscaled_thumb
    mov eax, [eax+0x18]
    test eax, eax
    jz unscaled_thumb
    cmp DWORD PTR [eax], 0xfbf7e0
    jne unscaled_thumb
    cmp DWORD PTR [eax+0x68], ui_scale_bits
    jne unscaled_thumb
    cmp DWORD PTR [eax+0x6c], ui_scale_bits
    jne unscaled_thumb
    mov eax, [eax+0x10]
    ret
unscaled_thumb:
    xor eax, eax
    ret

.globl scale_scrollbar_minimum_150
scale_scrollbar_minimum_150:
    cvtsi2ss xmm0, DWORD PTR [esi+0x27c]
    pushfd
    cmp DWORD PTR [esi+0x27c], 8
    jne minimum_done
    push eax
    call scaled_scrollbar_thumb_150
    test eax, eax
    jz minimum_unscaled
    mulss xmm0, DWORD PTR [ui_geometry_scale]
minimum_unscaled:
    pop eax
minimum_done:
    popfd
    ret

.globl scale_scrollbar_offset_150
scale_scrollbar_offset_150:
    pushfd
    push eax
    call scaled_scrollbar_thumb_150
    test eax, eax
    jz offset_done
    mov eax, [esi+0x38]
    sub eax, 0x05820672
    and eax, 0xffffffef
    cmp eax, 1
    ja scale_offset
    cmp DWORD PTR [esi+0x274], 1
    jle scale_offset
    test ecx, ecx
    jle scale_offset

    # These ItemGrids store the rounded range in screen pixels. Recover its
    # nearest logical integer before performing the stock half-range division.
    cvtsi2ss xmm2, ecx
    divss xmm2, DWORD PTR [ui_geometry_scale]
    addss xmm2, DWORD PTR [half_pixel]
    cvttss2si eax, xmm2
    sar eax, 1
    cvtsi2ss xmm2, eax
scale_offset:
    mulss xmm2, DWORD PTR [ui_geometry_scale]
offset_done:
    pop eax
    popfd
    addss xmm0, xmm2
    cvtsi2ss xmm2, ecx
    ret

# Quantize once in coordinates relative to the drawn rectangle. The stock
# MultiDrawable later subtracts the truncated origin from the integer pointer.
# Compensate that subtraction only for the HD scroll parts selected by the
# existing draw/hit dispatcher. Read the pointer before stock converted it.
align_rectangular_hit:
    mov edx, [esp]
    movq xmm0, [esp+0x34]
    movq xmm1, [edx]
    subps xmm0, xmm1
    cvttps2dq xmm2, xmm0
    cvtdq2ps xmm3, xmm2
    cmpltps xmm0, xmm3
    paddd xmm2, xmm0
    cvttps2dq xmm1, xmm1
    paddd xmm2, xmm1
    movq [ebx], xmm2
    jmp dispatch_scrollbar_hit

.globl align_scrollbar_hit_150
align_scrollbar_hit_150:
    push edi
    push 1
    pop edi
    jmp check_scrollbar_mask

.globl project_scrollbar_mask_150
project_scrollbar_mask_150:
    cmp DWORD PTR [ecx], 0xfbe1f4
    jne dispatch_scrollbar_hit
    push edi
    xor edi, edi

check_scrollbar_mask:
    mov eax, [esp+12]
    mov eax, [eax+4]
    mov eax, [ecx+eax*4+0xc]
    test eax, eax
    jz scrollbar_without_projected_mask
    cmp DWORD PTR [eax], 0xfbf7e0
    jne scrollbar_without_projected_mask
    cmp DWORD PTR [eax+0x78], 0
    jz scrollbar_without_projected_mask
    cmp DWORD PTR [eax+0x54], compact_nine_slice
    je project_scrollbar_hit
    cmp DWORD PTR [eax+0x54], 1
    jne scrollbar_without_projected_mask
    mov edx, ui_scale_bits
    cmp [eax+0x68], edx
    jne scrollbar_without_projected_mask
    cmp [eax+0x6c], edx
    je project_scrollbar_hit

scrollbar_without_projected_mask:
    test edi, edi
    pop edi
    jnz align_rectangular_hit
dispatch_scrollbar_hit:
    mov edx, [ecx]
    call DWORD PTR [edx+0x14]
    jmp 0xf94aba

# Quantize the pointer in the same grid as the physical mask. The existing
# alignment route truncates the origin in stock units, and the other route
# retains the origin convention of an ordinary MultiDrawable hit.
project_scrollbar_hit:
    mov edx, [esp+4]
    # Pass a temporary rectangle at zero. The caller's rectangle is shared
    # with layout and drawing. The state already lives in this hit's stack.
    sub esp, 8
    push 0
    push 0
    movq xmm0, [edx]
    movq xmm1, [edx+8]
    subps xmm1, xmm0
    movss xmm2, [mask_coordinate_scale]
    shufps xmm2, xmm2, 0
    divps xmm1, xmm2
    movq [esp+8], xmm1

    test edi, edi
    jz ordinary_mask_origin
    divps xmm0, [ui_geometry_scale]
    cvttps2dq xmm0, xmm0
    paddd xmm0, xmm0
    jmp mask_pointer
ordinary_mask_origin:
    divps xmm0, xmm2
    cvttps2dq xmm0, xmm0
mask_pointer:
    movq xmm1, [esp+0x48]
    divps xmm1, xmm2
    cvttps2dq xmm1, xmm1
    psubd xmm1, xmm0
    movq [ebx], xmm1
    mov edi, [esp+16]
    mov eax, [esp+28]
    mov DWORD PTR [eax], projected_scrollbar_mask_state
    push eax
    push ebx
    lea eax, [esp+8]
    push eax
    mov edx, [ecx]
    call DWORD PTR [edx+0x14]
    add esp, 32
    jmp 0xf94aba

# Recover the stock integer result before converting it back to screen units.
# The caller has already saved EDX. Round half away from zero, as in the
# serialized integer geometry values.
.macro scale_scroll_integer
    lea eax, [eax+eax*2]
    mov edx, eax
    not edx
    shr edx, 31
    add eax, edx
    sar eax, 1
.endm

.globl interpolate_scroll_arrow_150
interpolate_scroll_arrow_150:
    push ecx
    push edx
    mov eax, [esi+0x38]
    sub eax, 0x05820672
    and eax, 0xffffffef
    cmp eax, 1
    ja stock_interpolation
    mov al, [esi+0x285]
    cmp al, 1
    je interpolate_arrow
    cmp al, 6
    jne stock_interpolation
interpolate_arrow:
    cmp DWORD PTR [esi+0x274], 1
    jle stock_interpolation
    call scaled_scrollbar_thumb_150
    test eax, eax
    jz stock_interpolation
    movss xmm0, [esp+0x20]
    mov eax, [esi+0x260]
    cvtsi2ss xmm1, eax
    ucomiss xmm0, xmm1
    je interpolated

    # Quantizing a fractional grid must keep the value between the actual endpoints.
    divss xmm0, DWORD PTR [ui_geometry_scale]
    cvttss2si eax, xmm0
    scale_scroll_integer
    mov ecx, [esi+0x260]
    mov edx, [esi+0x25c]
    cmp ecx, edx
    jle clamp_interpolation
    xchg ecx, edx
clamp_interpolation:
    cmp eax, ecx
    cmovl eax, ecx
    cmp eax, edx
    cmovg eax, edx
    jmp interpolated
stock_interpolation:
    cvttss2si eax, DWORD PTR [esp+0x20]
interpolated:
    pop edx
    pop ecx
    jmp 0x53637a

.globl repeat_animation_table_arrow_150
repeat_animation_table_arrow_150:
    push eax
    push edx
    cmp DWORD PTR [esi+0x38], 0x05d16382
    jne stock_elapsed
    cmp DWORD PTR [esi+0x274], 60  # The managed profile scales the stock 40 px.
    jne stock_elapsed
    mov eax, [esi+0x2c]
    test eax, eax
    jz stock_elapsed
    cmp DWORD PTR [eax+0x38], 0x0c9c55f7
    jne stock_elapsed
    call scaled_scrollbar_thumb_150
    test eax, eax
    jz stock_elapsed
    fdiv DWORD PTR [ui_geometry_scale]
    fst DWORD PTR [esp+0x18]
    cvttss2si eax, DWORD PTR [esp+0x18]
    scale_scroll_integer
    mov [esp+0x18], eax
    fild DWORD PTR [esp+0x18]
    fstp DWORD PTR [esp+0x18]
    jmp repeat_elapsed
stock_elapsed:
    fst DWORD PTR [esp+0x18]
repeat_elapsed:
    pop edx
    pop eax
    fld1
    jmp 0x536236

.p2align 2
half_pixel: .float 0.5
.set scrollbar_scale_bits, ui_scale_bits
.set select_scrollbar_sprite, 0x53d9b0
.include "scrollbar-sprite-density.inc"
