.intel_syntax noprefix
.text
.globl browser_scrollbar_thumb_position
browser_scrollbar_thumb_position:
    # This call replaces the native tail jump and uses the original caller.
    pop edx
    lea eax, [edx+0x2f1ea0-0x5e953]
    cmp DWORD PTR [edx+0x371558-0x5e953], 10
    jne stock
    call eax

    # Preserve truncation toward zero in logical pixels, including a
    # negative position if the caller supplies one during an overscroll.
    cdq
    and edx, 1
    add eax, edx
    and eax, -2
    ret
stock:
    jmp eax
