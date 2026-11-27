.intel_syntax noprefix
.text

# Each entry replaces a WinScrollbar call to the drawable's measurement method.
# The method still receives its original arguments and cleans the call stack.
.macro scaled_grid_part window, part, parent, child, done, include_installer=1
    # Restrict the change to a vertical WinGrid bar or an authored installer bar.
    cmp DWORD PTR [\window+0x280], 2
    jne \done
    .ifdef CONTENT_INSTALLERS
        .if \include_installer
            cmp DWORD PTR [\window+0x38], 0x0614e58b
            je .Ldrawable\@
        .endif
    .endif
    mov \parent, [\window+0x2c]
    test \parent, \parent
    jz \done
    cmp DWORD PTR [\parent], 0xfbd3f8
    jne \done
    lea \child, [\window+0x250]
    cmp [\parent+0x458], \child
    jne \done

.Ldrawable\@:
    mov \child, [\window+0x204]
    test \child, \child
    jz \done
    cmp DWORD PTR [\child], 0xfbe1f4
    jne \done
    mov \child, [\child+\part*4+0xc]
    test \child, \child
    jz \done
    cmp DWORD PTR [\child], 0xfbf7e0
    jne \done
    cmp DWORD PTR [\child+0x68], 0x40000000
    jne \done
    cmp DWORD PTR [\child+0x6c], 0x40000000
    jne \done
.endm

.macro measure name, callee, argument, window, part, resume
.globl \name
\name:
    lea \argument, [esp+0x20]
    push \argument
    call \callee
    test al, al
    jz .Ldone\@
    scaled_grid_part \window, \part, edx, ecx, .Ldone\@

    movq xmm0, [esp+0x18]
    addps xmm0, xmm0
    movq [esp+0x18], xmm0
.Ldone\@:
    jmp \resume
.endm

measure preferred_vertical, edx, eax, edi, esi, 0x536769
.ifndef CONTENT_INSTALLERS
    .org 0x80
.endif
measure layout_parts, edx, eax, esi, edi, 0x536f67

.ifndef CONTENT_INSTALLERS
    .org 0x100
.endif
.globl thumb_minimum
thumb_minimum:
    cvtsi2ss xmm0, DWORD PTR [esi+0x27c]
    pushfd
    push eax
    push edx
    # The installer's serialized minimum already scales with its layout.
    scaled_grid_part esi, 3, edx, eax, .Lminimum_done, 0
    addss xmm0, xmm0
.Lminimum_done:
    pop edx
    pop eax
    popfd
    jmp 0x53743e

.ifndef CONTENT_INSTALLERS
    .org 0x170
.endif
.globl thumb_offset
thumb_offset:
    pushfd
    push eax
    push edx
    scaled_grid_part esi, 3, edx, eax, .Loffset_done
    # The stock half-range numerator contributes a fractional pixel to the
    # position, so it follows the same density as the track travel.
    addss xmm2, xmm2
.Loffset_done:
    pop edx
    pop eax
    popfd
    addss xmm0, xmm2
    cvtsi2ss xmm2, ecx
    jmp 0x53747d

.section .note.GNU-stack,"",@progbits
