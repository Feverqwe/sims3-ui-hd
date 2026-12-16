.intel_syntax noprefix
.text

.set image_base, 0x12c4000
.set loader_state, 0x12c5000
.set cached_water, 0x12c5004
.set cached_candidate, 0x12c5008
.set cached_candidate_type, 0x12c500c
.set cached_log_explicit, 0x12c5010
.set cached_log_implicit, 0x12c5014
.set cached_log_primary, 0x12c5018
.set cached_log_fallback, 0x12c501c
.set cached_log_lot, 0x12c5020
.set cached_log_manager, 0x12c5024
.set cached_local_loop, 0x12c5028
.set cached_water_cell_index, 0x12c502c

.set get_proc_address, 0xf95104
.set get_module_handle, 0xf95108
.set set_last_error, 0xf95114
.set create_thread, 0xf95244
.set get_last_error, 0xf95380
.set close_handle, 0xf95398

.macro push_address label
    .byte 0x68
    .long image_base + (\label - water_dispatch)
.endm

.macro dispatch_route cached, original
    mov eax, [\cached]
    test eax, eax
    jnz 2f
    cmp dword ptr [loader_state], 0
    jne 1f
    pushfd
    pushad
    call start_go
    popad
    popfd
1:
    .byte 0xe9
    .long \original - (image_base + (. - water_dispatch) + 4)
2:
    jmp eax
.endm

.macro resolve_route name, cached
    push_address \name
    push esi
    call dword ptr [get_proc_address]
    mov [\cached], eax
.endm

.macro stock_jump original
    .byte 0xe9
    .long \original - (image_base + (. - water_dispatch) + 4)
.endm

// Leave the caller's stack and thiscall receiver in place.
water_dispatch:
    dispatch_route cached_water, 0x620560

.ifdef route_neighbors
.org 0x24, 0x90
obstacle_insert_original:
    sub esp, 8
    push ebx
    push ebp
    stock_jump 0x62d535
.endif
.org 0x30, 0x90
candidate_dispatch:
    dispatch_route cached_candidate, 0x667db0

.ifdef route_neighbors
.org 0x54, 0x90
obstacle_erase_original:
    mov edx, [esp + 0x0c]
    push ebx
    stock_jump 0x62c1c5
.endif
.org 0x60, 0x90
candidate_type_dispatch:
    dispatch_route cached_candidate_type, 0x6685b0

.ifdef route_neighbors
.org 0x84, 0x90
full_event_original:
    push ebx
    mov ebx, [esp + 8]
    stock_jump 0xab1e65
.endif
.org 0x90, 0x90
start_go:
    xor eax, eax
    mov edx, 1
    lock cmpxchg [loader_state], edx
    jne busy
    push ebp
    mov ebp, esp
    push ebx
    sub esp, 512
    and esp, -16
    fxsave [esp]
    call dword ptr [get_last_error]
    mov ebx, eax
    push 0
    push 0
    push 0
    push_address load_go
    push 0
    push 0
    call dword ptr [create_thread]
    test eax, eax
    jz thread_failed
    push eax
    call dword ptr [close_handle]
    jmp restore_caller
thread_failed:
    mov dword ptr [loader_state], 2
restore_caller:
    push ebx
    call dword ptr [set_last_error]
    fxrstor [esp]
    lea esp, [ebp - 4]
    pop ebx
    pop ebp
busy:
    ret

load_go:
    push ebx
    push esi
    push_address kernel_name
    call dword ptr [get_module_handle]
    test eax, eax
    jz done
    push_address load_name
    push eax
    call dword ptr [get_proc_address]
    test eax, eax
    jz done

    // Resolve only in the executable directory and the Windows system path.
    push 0xa00
    push 0
    push_address dll_name
    call eax
    test eax, eax
    jz done
    mov esi, eax

    push_address ready_name
    push esi
    call dword ptr [get_proc_address]
    test eax, eax
    jz candidate_export
    call eax
    cmp eax, 1
    jne candidate_export
    push_address water_name
    push esi
    call dword ptr [get_proc_address]
    mov ebx, eax
    mov [cached_water], ebx

candidate_export:
    resolve_route candidate_name, cached_candidate
    resolve_route candidate_type_name, cached_candidate_type
    resolve_route log_explicit_name, cached_log_explicit
    resolve_route log_implicit_name, cached_log_implicit
    resolve_route log_primary_name, cached_log_primary
    resolve_route log_fallback_name, cached_log_fallback
    resolve_route log_lot_name, cached_log_lot
    resolve_route log_manager_name, cached_log_manager
    resolve_route local_loop_name, cached_local_loop
.ifdef route_neighbors
    call resolve_neighbor_entries
.endif
done:
    mov dword ptr [loader_state], 2
    pop esi
    pop ebx
    xor eax, eax
    ret 4

kernel_name:
    .asciz "kernel32.dll"
load_name:
    .asciz "LoadLibraryExW"
water_name:
    .asciz "StandWaterPath"
ready_name:
    .asciz "StandWaterReady"
candidate_name:
    .asciz "FocusedRouteCandidateScan"
candidate_type_name:
    .asciz "FocusedRouteCandidateHasType"
log_explicit_name:
    .asciz "RouteLogExplicit"
log_implicit_name:
    .asciz "RouteLogImplicit"
log_primary_name:
    .asciz "RouteLogPrimary"
log_fallback_name:
    .asciz "RouteLogFallback"
log_lot_name:
    .asciz "RouteLogLotTransition"
log_manager_name:
    .asciz "RouteLogManager"
local_loop_name:
    .asciz "RouteLocalTransitionLoop"
dll_name:
    .short 'S','i','m','s','3','U','I','H','D','R','o','u','t','e','.','d','l','l',0

.ifdef route_neighbors
.org 0x3e8, 0x90
    .byte 0xe9
    .long startup_full_event - . - 4
.endif
.org 0x400, 0x90
    dispatch_route cached_log_explicit, image_base + 0x500
.org 0x430, 0x90
    dispatch_route cached_log_implicit, image_base + 0x510
.org 0x460, 0x90
    dispatch_route cached_log_primary, 0x661b50
.org 0x490, 0x90
    dispatch_route cached_log_fallback, 0x661b50
.org 0x4c0, 0x90
    dispatch_route cached_log_lot, 0x61e500
.org 0x500, 0x90
    push ebp
    mov ebp, esp
    and esp, -16
    stock_jump 0x7642c6
.org 0x510, 0x90
    sub esp, 0x58
    xorps xmm0, xmm0
    stock_jump 0x7641d6
.org 0x520, 0x90
    sub esp, 0xd8
    stock_jump 0x82c6e6
.org 0x540, 0x90
    dispatch_route cached_log_manager, image_base + 0x520

.org 0x580, 0x90
    jmp local_retry_scope
local_dispatch:
    mov eax, [cached_local_loop]
    test eax, eax
    jnz local_loaded
    cmp dword ptr [loader_state], 0
    jne local_stock
    pushfd
    pushad
    call start_go
    popad
    popfd
local_stock:
    mov eax, [edi + 0x18]
    mov ecx, [eax + 0x14]
    stock_jump 0x61e648
local_loaded:
    mov ecx, esp
    push edi
    push ebp
    push ecx
    call eax
    add esp, 12
    mov esi, eax
    mov ebx, edx
    stock_jump 0x61e7d9

// Start the optional library after the world-load handler sets its flags.
.org 0x5c0, 0x90
world_load_preload:
    pushfd
    pushad
    call start_go
    popad
    popfd
    stock_jump 0x836190

.org 0x5e0, 0x90
local_retry_scope:
    mov eax, [ebp + 8]
    test eax, eax
    jz local_stock
    mov eax, [eax + 0x50]
    and eax, 0x0080001f
    cmp eax, 0x00800000
    jne local_stock
    push edx
    push dword ptr [ebp + 8]
    call local_retry_matches
    add esp, 4
    pop edx
    test eax, eax
    jz local_stock
    jmp local_dispatch

.org 0x620, 0x90
local_retry_leg:
    // The ninth thiscall argument holds the regional flags. Scope the
    // optional A* kernel to this call while keeping the result native.
    mov eax, [esp + 0x24]
    and eax, 0x0080001f
    cmp eax, 0x00800000
    jne local_leg_stock
    // Keep the scope on the native exception chain so a non-local unwind
    // removes it along with the call. The payload is the request descriptor.
    push dword ptr [esp + 4]
    push_address local_retry_handler
    push dword ptr fs:[0]
    mov dword ptr fs:[0], esp
    .rept 13
    push dword ptr [esp + 0x40]
    .endr
    .byte 0xe8
    .long 0x6410b0 - (image_base + (. - water_dispatch) + 4)
    mov edx, [esp]
    mov dword ptr fs:[0], edx
    add esp, 12
    ret 0x34
local_leg_stock:
    stock_jump 0x6410b0

local_retry_handler:
    mov eax, 1
    ret

local_retry_matches:
    push ebx
    push esi
    mov esi, [esp + 12]
    mov esi, [esi + 0x40]
    test esi, esi
    jz local_retry_no_match
    mov eax, dword ptr fs:[0]
    mov ecx, dword ptr fs:[8]
    mov edx, dword ptr fs:[4]
    sub edx, 12
    mov ebx, 64
local_retry_scan:
    cmp eax, ecx
    jb local_retry_no_match
    cmp eax, edx
    ja local_retry_no_match
    test eax, 3
    jnz local_retry_no_match
    .byte 0x81, 0x78, 4
    .long image_base + (local_retry_handler - water_dispatch)
    je local_retry_found
    lea ecx, [eax + 4]
    mov eax, [eax]
    dec ebx
    jnz local_retry_scan
local_retry_no_match:
    xor eax, eax
    pop esi
    pop ebx
    ret
local_retry_found:
    cmp dword ptr [eax + 8], esi
    sete al
    movzx eax, al
    pop esi
    pop ebx
    ret

// Only the water-cell loop uses this entry. On CPUs without SSE3 the cached
// target is the original x87 conversion.
.org 0x700, 0x90
water_cell_index_dispatch:
    mov eax, [cached_water_cell_index]
    test eax, eax
    jnz water_cell_index_jump
    push ebx
    push ecx
    mov eax, 1
    cpuid
    mov eax, 0x66d850
    test ecx, 1
    jz water_cell_index_cache
    .byte 0xb8
    .long image_base + (water_cell_index - water_dispatch)
water_cell_index_cache:
    pop ecx
    pop ebx
    mov [cached_water_cell_index], eax
water_cell_index_jump:
    jmp eax

water_cell_index:
    mov edx, [esp + 4]
    push esi
    sub esp, 8
    fnstcw word ptr [esp]
    movzx eax, word ptr [esp]
    not eax
    test al, 0x3f
    jnz water_cell_index_stock
    // Keep the original x87 subtraction and truncation to a 64-bit integer.
    // FISTTP truncates without changing the caller's x87 control word.
    fld dword ptr [esp + 28]
    fsub dword ptr [edx + 0xb8]
    fisttp qword ptr [esp]
    mov esi, [esp]
    shr esi, 2
    imul esi, [ecx + 4]
    fld dword ptr [esp + 20]
    fsub dword ptr [edx + 0xb4]
    fisttp qword ptr [esp]
    mov eax, [esp]
    shr eax, 2
    add eax, esi
    add esp, 8
    pop esi
    ret 16
water_cell_index_stock:
    add esp, 8
    pop esi
    stock_jump 0x66d850

.ifdef route_neighbors
.include "route-neighbor-loader.S"
.endif
