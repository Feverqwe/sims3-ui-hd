.intel_syntax noprefix
.text
.ifdef UI_SCALE_150
    .include "browser-scale-150.inc"
.endif
.globl browser_scrollbar_thumb_length
browser_scrollbar_thumb_length:
    mov eax, [esp]
    add eax, 0x2f1ea0 - 0x5e8c2
    .ifdef UI_SCALE_150
        mov edx, [esp]
        cmp DWORD PTR [edx+0x371558-0x5e8c2], browser_scrollbar_marker
        jne stock
        call logical_extent
logical_extent:
        pop edx
        fdiv DWORD PTR [edx+profile_scale-logical_extent]
        call eax
        project_browser_pixel
        ret
stock:
        call eax
        ret
        .p2align 2
profile_scale: .float 1.5
    .else
        call eax
        mov edx, [esp]
        cmp DWORD PTR [edx+0x371558-0x5e8c2], 10
        jne done
        # Truncation to the next lower even pixel matches stock truncation
        # in logical coordinates. The original min/max clamps still follow.
        and eax, -2
done:
        ret
    .endif
