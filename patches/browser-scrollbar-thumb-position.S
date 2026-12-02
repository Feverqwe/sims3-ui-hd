.intel_syntax noprefix
.text
.ifdef UI_SCALE_150
    .include "browser-scale-150.inc"
.endif
.globl browser_scrollbar_thumb_position
browser_scrollbar_thumb_position:
    # This call replaces the native tail jump and uses the original caller.
    pop edx
    lea eax, [edx+0x2f1ea0-0x5e953]
    .ifdef UI_SCALE_150
        cmp DWORD PTR [edx+0x371558-0x5e953], browser_scrollbar_marker
        jne stock
        call logical_position
logical_position:
        pop edx
        fdiv DWORD PTR [edx+profile_scale-logical_position]
        call eax
        project_browser_pixel
        ret
        .p2align 2
profile_scale: .float 1.5
    .else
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
    .endif
stock:
    jmp eax
