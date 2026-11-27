.intel_syntax noprefix
.code32
.text
.globl measure_graphics_slider

# Hook SliderMultiDrawable::Measure, scoped to the call in WinSlider::Layout
# and to the graphics options group. ESI is the WinSlider at that call site.
measure_graphics_slider:
    cmp DWORD PTR [esp], 0x53994c
    jne original
    mov edx, [esi+0x2c]
    test edx, edx
    jz original
    mov edx, [edx+0x2c]
    test edx, edx
    jz original
    cmp DWORD PTR [edx+0x38], 0xa83f6210
    jne original
    mov edx, [edx+0x2c]
    test edx, edx
    jz original
    cmp DWORD PTR [edx+0x38], 0xa83f6206
    jne original
    mov eax, [esp+12]
    mov edx, [ecx+eax*4+0x0c]
    test edx, edx
    jz original
    cmp DWORD PTR [edx], 0xfbf7e0
    jne original

    push ebx
    push edi
    mov ebx, [esp+12]
    mov edi, edx
    push 0
    push DWORD PTR [esp+20]
    push ebx
    mov ecx, edi
    call 0x53e1e0
    test al, al
    jz finish
    movq xmm0, [ebx]
    movq xmm1, [edi+0x68]
    mulps xmm0, xmm1
    movq [ebx], xmm0
finish:
    pop edi
    pop ebx
    ret 12

original:
    mov eax, [esp+12]
    mov ecx, [ecx+eax*4+0x0c]
    jmp 0x534bf8
