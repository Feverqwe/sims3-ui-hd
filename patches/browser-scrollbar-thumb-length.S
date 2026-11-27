.intel_syntax noprefix
.text
.globl browser_scrollbar_thumb_length
browser_scrollbar_thumb_length:
    mov eax, [esp]
    add eax, 0x2f1ea0 - 0x5e8c2
    call eax
    mov edx, [esp]
    cmp DWORD PTR [edx+0x371558-0x5e8c2], 10
    jne done
    # Truncation to the next lower even pixel matches stock truncation
    # in logical coordinates. The original min/max clamps still follow.
    and eax, -2
done:
    ret
