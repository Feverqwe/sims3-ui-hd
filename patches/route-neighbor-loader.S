// Included by route-water-loader.S for profiles that support neighbor reuse.
.set cached_neighbor_request, 0x12c5030
.set cached_neighbor_upper, 0x12c5034
.set cached_obstacle_insert, 0x12c5038
.set cached_obstacle_erase, 0x12c503c
.set cached_full_event, 0x12c5040
.set neighbor_startup_gate, 0x12c5044
.set cached_drain_begin, 0x12c5048
.set cached_drain_end, 0x12c504c
.set neighbor_observe, 0x12c506c
.set neighbor_observe_thread, 0x12c5070

.macro near_jump label
    .byte 0xe9
    .long \label - . - 4
.endm

.org 0x780, 0x90
    near_jump startup_obstacle_insert
.org 0x797, 0x90
    near_jump startup_obstacle_erase

.org 0x7b0, 0x90
    pushfd
    cmp dword ptr [loader_state], 2
    jne 1f
    cmp dword ptr [cached_neighbor_request], 0
    je 1f
    popfd
    jmp dword ptr [cached_neighbor_request]
1:
    popfd
    stock_jump 0x81b2a0

.org 0x7d0, 0x90
    near_jump startup_upper_relink

.org 0x7f0, 0x90
neighbor_upper_original:
    // Replay the original entry bytes verbatim.
    .byte 0x55,0x8b,0xe9,0x80,0xbd,0x74,0x09,0x00,0x00,0x00
    stock_jump 0x82b81a

// Zero can become the enabled sentinel only while no stock writer owns a count.
.macro reserve_startup_writer warm
    mov eax, [neighbor_startup_gate]
1:
    cmp eax, -1
    je \warm
    lea edx, [eax + 1]
    lock cmpxchg [neighbor_startup_gate], edx
    jne 1b
.endm

.macro startup_writer label, cached, original, stack_bytes
\label:
    pushfd
    push eax
    push edx
    reserve_startup_writer 2f
    pop edx
    pop eax
    popfd
    .rept \stack_bytes / 4
        push dword ptr [esp + \stack_bytes]
    .endr
    call \original
    pushfd
    lock dec dword ptr [neighbor_startup_gate]
    popfd
    ret \stack_bytes
2:
    pop edx
    pop eax
    popfd
    jmp dword ptr [\cached]
.endm

.org 0x800, 0x90
startup_writer startup_full_event, cached_full_event, full_event_original, 8
startup_writer startup_upper_relink, cached_neighbor_upper, neighbor_upper_original, 8
startup_writer startup_obstacle_insert, cached_obstacle_insert, obstacle_insert_original, 12
startup_writer startup_obstacle_erase, cached_obstacle_erase, obstacle_erase_original, 12

.macro call_drain_scope slot
    pushfd
    pushad
    mov ebx, esp
    and esp, -16
    sub esp, 512
    fxsave [esp]
    call dword ptr [\slot]
    fxrstor [esp]
    mov esp, ebx
    popad
    popfd
.endm

.macro drain_epilogue
    pop edi
    pop esi
    pop ebp
    pop ebx
    stock_jump 0x666b58
.endm

.org 0x920, 0x90
    // Reuse the stock comparison. The empty branch never owns a writer.
    jz 3f
    pushfd
    push eax
    push edx
    reserve_startup_writer 2f
    pop edx
    pop eax
    popfd
    stock_jump 0x666a59
2:
    pop edx
    pop eax
    popfd
    call_drain_scope cached_drain_begin
    stock_jump 0x666a59
3:
    drain_epilogue

.org 0x990, 0x90
    mov byte ptr [ebx + 0x4c], 0
    pushfd
    cmp dword ptr [neighbor_startup_gate], -1
    je 1f
    lock dec dword ptr [neighbor_startup_gate]
    popfd
    drain_epilogue
1:
    popfd
    call_drain_scope cached_drain_end
    drain_epilogue

.macro neighbor_read_begin offset, slot
    .org \offset, 0x90
    pushfd
    cmp byte ptr [neighbor_observe], 0
    je 1f
    push eax
    mov eax, fs:[0x24]
    cmp eax, [neighbor_observe_thread]
    pop eax
    jne 1f
    popfd
    jmp dword ptr [\slot]
1:
    popfd
.endm

.set conversion_parent_slot, 0x12c5050
.set link_flags_slot, 0x12c5054
.set link_target_slot, 0x12c5058
.set direction_first_slot, 0x12c505c
.set direction_second_slot, 0x12c5060
.set direction_third_slot, 0x12c5064
.set direction_fourth_slot, 0x12c5068

.org 0xa00, 0x90
neighbor_request_name:
    .asciz "RouteNeighborRequestEntry"
neighbor_upper_name:
    .asciz "RouteNeighborUpperRelink"
obstacle_insert_name:
    .asciz "RouteObstacleInsert"
obstacle_erase_name:
    .asciz "RouteObstacleErase"
full_event_name:
    .asciz "RouteFullLotEvent"
drain_begin_name:
    .asciz "RouteBeginNeighborWriter"
drain_end_name:
    .asciz "RouteEndNeighborWriter"

conversion_parent_name:
    .asciz "conversion_parent_probe"
link_flags_name:
    .asciz "link_flags_probe"
link_target_name:
    .asciz "link_target_probe"
direction_first_name:
    .asciz "direction_first_probe"
direction_second_name:
    .asciz "direction_second_probe"
direction_third_name:
    .asciz "direction_third_probe"
direction_fourth_name:
    .asciz "direction_fourth_probe"

resolve_candidate_scopes:
    resolve_route candidate_reset_name, cached_candidate_reset
    test eax, eax
    jz 1f
    resolve_route candidate_pool_name, cached_candidate_pool
    test eax, eax
    jz 1f
    resolve_route candidate_delete_name, cached_candidate_delete
    test eax, eax
    jz 1f
    mov dword ptr [candidate_scopes_ready], 1
1:
    ret
candidate_reset_name:
    .asciz "RouteStandCandidateReset"
candidate_pool_name:
    .asciz "RouteStandCandidatePool"
candidate_delete_name:
    .asciz "RouteStandCandidateDelete"

neighbor_read_begin 0xc00, conversion_parent_slot
    mov eax, [edi + 8]
    mov [esi + 8], eax
    stock_jump 0x66a32d

neighbor_read_begin 0xc40, link_flags_slot
    mov eax, [eax + 4]
    and al, 3
    stock_jump 0x66a055

neighbor_read_begin 0xc80, link_target_slot
    mov edx, [edx + ecx*4 + 0x0c]
    shl ecx, 8
    stock_jump 0x66a0f2

neighbor_read_begin 0xcc0, direction_first_slot
    mov eax, [esp + 4]
    cmp eax, [ecx + 0x0c]
    stock_jump 0x669fb7

neighbor_read_begin 0xd00, direction_second_slot
    cmp eax, [ecx + 0x10]
    je 2f
    stock_jump 0x669fcb
2:
    stock_jump 0x669fc3

neighbor_read_begin 0xd40, direction_third_slot
    cmp eax, [ecx + 0x14]
    je 2f
    stock_jump 0x669fd8
2:
    stock_jump 0x669fd0

neighbor_read_begin 0xd80, direction_fourth_slot
    xor edx, edx
    cmp eax, [ecx + 0x18]
    stock_jump 0x669fdd

.org 0xe00, 0x90
resolve_neighbor_entries:
    resolve_route neighbor_request_name, cached_neighbor_request
    resolve_route neighbor_upper_name, cached_neighbor_upper
    resolve_route obstacle_insert_name, cached_obstacle_insert
    resolve_route obstacle_erase_name, cached_obstacle_erase
    resolve_route full_event_name, cached_full_event
    resolve_route drain_begin_name, cached_drain_begin
    resolve_route drain_end_name, cached_drain_end
    call resolve_neighbor_reads
    call resolve_candidate_scopes
    ret
resolve_neighbor_reads:
    resolve_route conversion_parent_name, conversion_parent_slot
    resolve_route link_flags_name, link_flags_slot
    resolve_route link_target_name, link_target_slot
    resolve_route direction_first_name, direction_first_slot
    resolve_route direction_second_name, direction_second_slot
    resolve_route direction_third_name, direction_third_slot
    resolve_route direction_fourth_name, direction_fourth_slot
    ret

.set cached_candidate_reset, 0x12c5074
.set cached_candidate_pool, 0x12c5078
.set cached_candidate_delete, 0x12c507c
.set candidate_scopes_ready, 0x12c5080

.macro candidate_scope slot, original
    pushfd
    push eax
    push edx
    call enter_candidate_startup
    jc 2f
    pop edx
    pop eax
    popfd
    push dword ptr [esp+4]
    call \original
    near_jump leave_candidate_startup
2:
    pop edx
    pop eax
    cmp dword ptr [loader_state], 2
    jne 1f
    cmp dword ptr [candidate_scopes_ready], 1
    jne 1f
    popfd
    jmp dword ptr [\slot]
1:
    popfd
    near_jump \original
.endm

.org 0xf00, 0x90
    candidate_scope cached_candidate_reset, candidate_reset_original
candidate_reset_original:
    push ebx
    mov ebx, [esp+8]
    stock_jump 0x61e325

.org 0xf48, 0x90
    candidate_scope cached_candidate_pool, candidate_pool_original
candidate_pool_original:
    sub esp, 0x54
    push ebx
    push ebp
    stock_jump 0x635b75

.org 0xf90, 0x90
    candidate_scope cached_candidate_delete, candidate_delete_original
candidate_delete_original:
    stock_jump 0x61eb20

enter_candidate_startup:
    reserve_startup_writer 2f
    clc
    ret
2:
    stc
    ret

leave_candidate_startup:
    pushfd
    lock dec dword ptr [neighbor_startup_gate]
    popfd
    ret 4
