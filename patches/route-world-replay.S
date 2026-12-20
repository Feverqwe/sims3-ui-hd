.intel_syntax noprefix
.text

.set startup_writers, 0x12db05c
.set native_slots, 0x12db060
.set writer_base, 0x12dc000
.set loader_status, 0x12db000
.set search_target, 0x12db0c0
.set frontier, 0x12db0c4
.set trace_slot, 0x12db0cc

.macro writer ordinal, arguments
    .set offset, \ordinal*0x80
    .org offset, 0x90
    pushfd
    push eax
    push edx
    mov eax, [startup_writers]
1:
    test eax, eax
    js 2f
    lea edx, [eax+1]
    lock cmpxchg [startup_writers], edx
    jne 1b
    pop edx
    pop eax
    popfd
    .rept \arguments/4
        push dword ptr [esp+\arguments]
    .endr
    call 3f
    pushfd
    lock dec dword ptr [startup_writers]
    popfd
    ret \arguments
2:
    pop edx
    pop eax
    popfd
    jmp dword ptr [native_slots+\ordinal*4]
    .org offset+0x60, 0x90
3:
.endm

.macro world_bootstrap
    .org 0xe40, 0x90
    push writer_base+0xe80
    push esi
    call dword ptr [0xf95104]
    test eax, eax
    jz 1f
    push 0x6762b9
    push 0x11d9128
    push writer_base
    push loader_status
    call eax
    add esp, 16
1:
    .byte 0xe9
    .long 0x12d92af - writer_base - (. - world_bootstrap_base) - 4
    .org 0xe7c, 0x90
    .long 1 # Supports the prepared world boundary and relay state.
    .org 0xe80, 0x90
    .asciz "ConfigureExecutableWorldReplay"
.endm

.macro world_entry
    .org 0xc00, 0x90
    pushfd
    push eax
    push edx
    cmp dword ptr [loader_status], 2
    jne 1f
    cmp dword ptr [search_target], 0
    jne 2f
1:
    mov eax, [startup_writers]
3:
    test eax, eax
    js 4f
    lea edx, [eax+1]
    lock cmpxchg [startup_writers], edx
    jne 3b
    pop edx
    pop eax
    popfd
    .rept 7
        push dword ptr [esp+28]
    .endr
    call 5f
    pushfd
    lock dec dword ptr [startup_writers]
    popfd
    ret 28
4:
    cmp dword ptr [search_target], 0
    jne 2f
    pop edx
    pop eax
    popfd
    jmp 5f
2:
    pop edx
    pop eax
    popfd
    jmp dword ptr [search_target]
    .org 0xc80, 0x90
5:
.endm

.macro track_pop offset
    .org \offset, 0x90
    pushfd
    cmp eax, [frontier]
    jne 1f
    push ecx
    mov ecx, [eax+0xc]
    mov [frontier], ecx
    inc dword ptr [frontier+4]
    pop ecx
1:
    cmp dword ptr [trace_slot], 0
    je 2f
    push edi
    push edx
    mov edi, [trace_slot]
    mov edx, [edi]
    cmp edx, 0x100000
    jae 3f
    mov [edi+edx*4+4], eax
    inc dword ptr [edi]
3:
    pop edx
    pop edi
2:
    popfd
    jmp 4f
    .org \offset+0x50, 0x90
4:
.endm

.macro lock_dispatch ordinal
    .org \ordinal*0x80, 0x90
    pushfd
    cmp dword ptr [startup_writers], 0
    js 1f
    popfd
    jmp 2f
1:
    popfd
    jmp dword ptr [native_slots+\ordinal*4]
    .org \ordinal*0x80+0x60, 0x90
2:
.endm

# The displaced stock instructions follow each relay. Operands use the
# reference layout and are rebound when the profile places the sections.
world_bootstrap_base:
# notify
writer 0, 8
.byte 0x8b, 0x44, 0x24, 0x04, 0x81, 0xec, 0x10, 0x01, 0x00, 0x00, 0xe9, 0x9b, 0x92, 0x55, 0xff
# terrain
writer 1, 0
.byte 0x51, 0x53, 0x56, 0x8b, 0xf1, 0xe9, 0x4b, 0xdf, 0x54, 0xff
# pending
writer 2, 0
.byte 0xe8, 0x6b, 0xd1, 0x54, 0xff, 0xe9, 0x4b, 0xf5, 0x46, 0xff
# parcel load
writer 3, 8
.byte 0x55, 0x8b, 0xec, 0x83, 0xe4, 0xf0, 0xe9, 0xab, 0xee, 0x98, 0xff
# parcel advance
writer 4, 16
.byte 0x55, 0x8b, 0xec, 0x83, 0xe4, 0xf0, 0xe9, 0x2b, 0x00, 0x99, 0xff
# grid add
writer 5, 16
.byte 0x83, 0xec, 0x1c, 0x53, 0x8b, 0x5c, 0x24, 0x24, 0xe9, 0xeb, 0xb3, 0x35, 0xff
# grid clear
writer 6, 0
.byte 0x6a, 0x01, 0xe8, 0x09, 0x98, 0x35, 0xff, 0xe9, 0x5b, 0xb3, 0x35, 0xff
# grid owner
writer 7, 4
.byte 0x56, 0x8b, 0xf1, 0xe8, 0x38, 0xb1, 0x35, 0xff, 0xe9, 0x5b, 0xe7, 0x35, 0xff
# remove id
writer 8, 16
.byte 0x83, 0xec, 0x34, 0x8b, 0x44, 0x24, 0x38, 0xe9, 0x9b, 0x92, 0x35, 0xff
# remove object
writer 9, 12
.byte 0x83, 0xec, 0x0c, 0x53, 0x55, 0xe9, 0x1b, 0xb4, 0x35, 0xff
# remove outer
writer 10, 16
.byte 0x83, 0xec, 0x10, 0x55, 0x32, 0xc0, 0xe9, 0xeb, 0xee, 0x54, 0xff
# remove compound
writer 11, 16
.byte 0x83, 0xec, 0x08, 0x53, 0x55, 0x56, 0xe9, 0x3b, 0xfb, 0x54, 0xff
# replace editor
writer 12, 16
.byte 0x81, 0xec, 0x24, 0x01, 0x00, 0x00, 0xe9, 0x0b, 0x2b, 0x7f, 0xff
# polygon
writer 13, 12
.byte 0x55, 0x8b, 0xec, 0x83, 0xe4, 0xf0, 0xe9, 0xbb, 0x54, 0x55, 0xff
# world load
writer 14, 8
.byte 0x55, 0x8b, 0xec, 0x83, 0xe4, 0xf0, 0xe9, 0x5b, 0xf5, 0x98, 0xff
# router replace
writer 15, 4
.byte 0x56, 0x8b, 0xf1, 0x80, 0xbe, 0x74, 0x09, 0x00, 0x00, 0x00, 0xe9, 0xdb, 0x87, 0x55, 0xff
# router dialog
writer 16, 4
.byte 0x8b, 0x44, 0x24, 0x04, 0x85, 0xc0, 0xe9, 0xab, 0xdf, 0x54, 0xff
# manager remove
writer 17, 8
.byte 0x83, 0xec, 0x08, 0x56, 0x57, 0xe9, 0xdb, 0xd7, 0x54, 0xff
# outer lock
lock_dispatch 18
.byte 0xe9, 0x8b, 0x4d, 0x20, 0xff
# compound lock
lock_dispatch 19
.byte 0xe9, 0x0b, 0x4d, 0x20, 0xff
# editor lock
lock_dispatch 20
.byte 0xff, 0x25, 0x2c, 0x51, 0xf9, 0x00
# polygon lock
lock_dispatch 21
.byte 0xe9, 0x0b, 0x4c, 0x20, 0xff
# archive transition
writer 22, 8
.byte 0x83, 0xec, 0x20, 0x55, 0x8b, 0xe9, 0xe9, 0xdb, 0x00, 0x99, 0xff
# world attach
writer 23, 8
.byte 0x83, 0xec, 0x1c, 0x53, 0x55, 0xe9, 0xeb, 0x56, 0x98, 0xff
world_entry
.byte 0x83, 0xec, 0x3c, 0x53, 0x8b, 0x5c, 0x24, 0x58, 0xe9, 0xdb, 0x95, 0x39, 0xff
track_pop 3328
.byte 0x8b, 0x48, 0x0c, 0x89, 0x4d, 0x20, 0xe9, 0xf4, 0x96, 0x39, 0xff
track_pop 3424
.byte 0x8b, 0x48, 0x0c, 0x89, 0x4d, 0x20, 0xe9, 0x1b, 0x99, 0x39, 0xff
track_pop 3520
.byte 0x8b, 0x50, 0x0c, 0x89, 0x55, 0x20, 0xe9, 0xe2, 0x9a, 0x39, 0xff
world_bootstrap

# The positive replay uses the same loader and world entry. The prepared
# boundary sees EBP = workspace, EBX = options and the stock frame at ESP.
.set prepared_thread, 0x12db0e0
.set prepared_workspace, 0x12db0e4
.set prepared_dispatch, 0x12db0e8

.org 0xf00, 0x90
    pushfd
    push edx
    mov edx, fs:[0x24]
    cmp edx, [prepared_thread]
    jne 1f
    cmp ebp, [prepared_workspace]
    jne 1f
    pop edx
    pushad
    mov esi, esp
    and esp, -16
    sub esp, 0x360
    fxsave [esp]
    lea edi, [esp+0x200]
    # The original ESI is saved by pushad. Keep the saved frame in EDX.
    mov edx, esi
    mov esi, ebp
    mov ecx, 0x88/4
    cld
    rep movsd
    mov esi, ebx
    mov ecx, 0xc0/4
    rep movsd
    mov esi, edx
    fnstcw [edi]
    fnstsw [edi+2]
    stmxcsr [edi+4]
    mov eax, [esi+0x48]
    mov [edi+8], eax
    mov eax, [esi+0x84]
    mov [edi+0xc], eax
    movzx edx, byte ptr [esp+4]
    lea ecx, [esi+0x24]
    lea eax, [esp+0x200]
    push edx
    push ecx
    push eax
    call [prepared_dispatch]
    add esp, 12
    fxrstor [esp]
    mov esp, esi
    test eax, eax
    jz 2f
    mov [esp+0x1c], eax
    popad
    popfd
    .byte 0xe9
    .long 0x676c0a - writer_base - (. - world_bootstrap_base) - 4
2:
    popad
    jmp 3f
1:
    pop edx
3:
    popfd
    movss xmm0, dword ptr [ebx+0x6c]
    xorps xmm2, xmm2
    .byte 0xe9
    .long 0x6763b8 - writer_base - (. - world_bootstrap_base) - 4

# The stock path builder has a fourth arena pop, with ESI = workspace.
# Record it only during a positive capture.
.org 0x1000, 0x90
    pushfd
    push edx
    mov edx, fs:[0x24]
    cmp edx, [prepared_thread]
    jne 4f
    cmp esi, [prepared_workspace]
    jne 4f
    cmp eax, [frontier]
    jne 4f
    mov edx, [eax+0xc]
    mov [frontier], edx
    inc dword ptr [frontier+4]
4:
    pop edx
    popfd
    mov ecx, [eax+0xc]
    mov [esi+0x20], ecx
    .byte 0xe9
    .long 0x6760eb - writer_base - (. - world_bootstrap_base) - 4
