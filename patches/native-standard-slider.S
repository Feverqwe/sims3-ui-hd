.intel_syntax noprefix
.code32
.text
.ifdef UI_SCALE_150
    .include "ui-geometry-scale.inc"
.endif
.globl measure_standard_slider

# WinSlider::Layout is the only caller that needs a screen-space size.
measure_standard_slider:
    cmp DWORD PTR [esp], 0x53994c
    jne original
    mov eax, [esp+12]
    mov edx, [ecx+eax*4+0x0c]
    test edx, edx
    jz original
    cmp DWORD PTR [edx], 0xfbf7e0
    je measure
    cmp DWORD PTR [edx], 0xfbd610
    jne original
    cmp eax, 1
    jne original
    cmp DWORD PTR [esi+0x38], 0x72c62d14
    jne original
    .ifdef UI_SCALE_150
        cmp DWORD PTR [edx+0x10], ui_scale_bits
    .else
        cmp DWORD PTR [edx+0x10], 0x40000000
    .endif
    jne original

measure:
    push ebx
    push edi
    mov ebx, [esp+12]
    mov edi, edx
    push 0
    push DWORD PTR [esp+20]
    push ebx
    mov ecx, edi
    mov eax, [ecx]
    call DWORD PTR [eax+0x18]
    test al, al
    jz finish

    cmp DWORD PTR [edi], 0xfbd610
    je color_thumb
    mov edx, [edi+0x68]
    cmp [edi+0x6c], edx
    jne finish
    .ifdef UI_SCALE_150
        cmp edx, ui_scale_bits
    .else
        cmp edx, 0x40000000
    .endif
    je normalized_size
    # The compact Build tracks use a 0.6 factor at stock scale.
    .ifdef UI_SCALE_150
        cmp edx, 0x3f666666  # 0.6 × 1.5
    .else
        cmp edx, 0x3f99999a  # 0.6 × 2
    .endif
    jne finish
    mov ecx, OFFSET FLAT:track_size
    mov edi, OFFSET FLAT:track_size+8
    jmp compare_size

color_thumb:
    mov ecx, OFFSET FLAT:pointer_size
    mov edi, OFFSET FLAT:pointer_size+8
    jmp compare_size

normalized_size:
    # These are the logical sizes of the atlas sprites in the supported
    # layouts. Full-physical-size images retain the original measurement.
    mov ecx, OFFSET FLAT:normal_sizes
    mov edi, OFFSET FLAT:normal_sizes_end
compare_size:
    mov edx, [ecx]
    cmp [ebx], edx
    jne next_size
    mov edx, [ecx+4]
    cmp [ebx+4], edx
    je scale_size
next_size:
    add ecx, 8
    cmp ecx, edi
    jne compare_size
    jmp finish

scale_size:
    movq xmm0, [ebx]
    .ifdef UI_SCALE_150
        mulps xmm0, XMMWORD PTR [ui_geometry_scale]
    .else
        addps xmm0, xmm0
    .endif
    movq [ebx], xmm0
finish:
    pop edi
    pop ebx
    ret 12
original:
    mov eax, [esp+12]
    mov ecx, [ecx+eax*4+0x0c]
    jmp 0x534bf8

normal_sizes:
    .float 24, 44
    .float 19, 34
pointer_size:
    .float 22, 45
    .float 109, 9
    .float 163, 29
    .float 2, 9
track_size:
    .float 145, 12
normal_sizes_end:
