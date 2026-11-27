.intel_syntax noprefix
.code32
.text
.globl graphics_slider_mouse_down
.globl graphics_slider_mouse_up

# Forward the original right-button gesture to the managed numeric-input
# handler without starting a native drag or sending a value-change event.
graphics_slider_mouse_down:
    cmp DWORD PTR [esp+16], 1002
    jne original_down
    call is_graphics_slider
    je unhandled
original_down:
    fld DWORD PTR [esp+8]
    push esi
    jmp 0x539005

graphics_slider_mouse_up:
    cmp DWORD PTR [esp+16], 1002
    jne original_up
    call is_graphics_slider
    je unhandled
original_up:
    push esi
    mov esi, ecx
    test esi, esi
    jmp 0x5390b5

unhandled:
    xor al, al
    ret 16

# Return ZF set for a graphics options slider. ECX is the WinSlider.
is_graphics_slider:
    mov edx, [ecx+0x2c]
    test edx, edx
    jz outside
    mov edx, [edx+0x2c]
    test edx, edx
    jz outside
    cmp DWORD PTR [edx+0x38], 0xa83f6210
    jne end_check
    mov edx, [edx+0x2c]
    test edx, edx
    jz outside
    cmp DWORD PTR [edx+0x38], 0xa83f6206
end_check:
    ret
outside:
    or edx, 1
    ret
