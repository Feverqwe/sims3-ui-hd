.intel_syntax noprefix
.code32
.text
.globl spinner_frame_size

spinner_frame_size:
    mov edx, [edx+0x18]
    cmp DWORD PTR [esp], 0x53cdc9   # WinSpinner::LayoutChildren measurement
    jne original                   # The same MultiDrawable slot serves WinScrollbar.
    cmp edx, 0x53e1e0               # StdDrawable::GetPreferredSize
    jne original
    cmp DWORD PTR [ecx+0x54], 1     # Nine-slice
    jne original
    push ecx
    push DWORD PTR [esp+16]
    push DWORD PTR [esp+16]
    push DWORD PTR [esp+16]
    call edx
    pop ecx
    test al, al
    jz done
    mov edx, [esp+4]
    movq xmm0, QWORD PTR [edx]
    movq xmm1, QWORD PTR [ecx+0x68] # Authored ScaleFactor
    mulps xmm0, xmm1
    movq QWORD PTR [edx], xmm0
done:
    ret 12
original:
    jmp edx
