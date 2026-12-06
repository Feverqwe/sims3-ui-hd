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
.macro align_pointer origin, pointer
    movss xmm0, [esp+\pointer]
    subss xmm0, [ecx+\origin]
    cvttss2si edx, xmm0
    cvtsi2ss xmm1, edx
    ucomiss xmm0, xmm1
    sbb edx, 0
    cvttss2si eax, DWORD PTR [ecx+\origin]
    add edx, eax
    mov [ebx+\origin], edx
.endm

.globl align_scrollbar_hit_150
align_scrollbar_hit_150:
    push ecx
    mov ecx, [esp+4]
    align_pointer 0, 0x38
    align_pointer 4, 0x3c
    pop ecx
    jmp 0xf94ab5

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
