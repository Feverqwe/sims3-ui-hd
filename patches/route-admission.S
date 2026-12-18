.intel_syntax noprefix
.text

.set get_proc_address, 0xf95104
.set get_module_handle, 0xf95108
.set set_last_error, 0xf95114
.set get_last_error, 0xf95380
.set create_thread, 0xf95244
.set close_handle, 0xf95398

.extern admission_state
.set status, 0
.set first_export, 4
.set next_export, 8
.set primary_export, 12
.set fallback_export, 16
.set matches_export, 20
.set first_target, 24
.set next_target, 28
.set primary_target, 32
.set fallback_target, 36
.set stock_gate, 40
.set local_dispatch, 44
.set world_target, 48
.set retry_export, 56
.set retry_target, 60
.set stock_put, 64
.set stock_pop, 68
.set wide_put, 72
.set wide_pop, 76
.set resume_constructor, 80
.set resume_budget, 84
.set gather_target, 88

.macro dispatch slot, target
    cmp dword ptr [admission_state+status], 2
    je 1f
    jmp dword ptr [admission_state+\target]
1:
    jmp dword ptr [admission_state+\slot]
.endm

.globl admission_first
admission_first:
    dispatch first_export, first_target
.globl admission_next
admission_next:
    dispatch next_export, next_target
.globl admission_primary
admission_primary:
    dispatch primary_export, primary_target
.globl admission_fallback
admission_fallback:
    dispatch fallback_export, fallback_target

.globl admission_gate
admission_gate:
    cmp dword ptr [admission_state+status], 2
    jne original_gate
    mov eax, [ebp+8]
    test eax, eax
    jz original_gate
    mov eax, [eax+0x50]
    // Keep the original entry offsets while extending the mode checks.
    .byte 0xe9
    .long check_local_modes - . - 4
    .fill 16, 1, 0x90
check_scope:
    push ecx
    push edx
    push eax
    call dword ptr [admission_state+matches_export]
    add esp, 4
    pop edx
    pop ecx
    test eax, eax
    jz original_gate
    jmp dword ptr [admission_state+local_dispatch]
original_gate:
    jmp dword ptr [admission_state+stock_gate]

.macro require_export name, slot
    .byte 0x68
    .long \name
    push esi
    call dword ptr [get_proc_address]
    test eax, eax
    jz unavailable
    mov [admission_state+\slot], eax
.endm

.globl admission_world
admission_world:
    pushfd
    pushad
    call admission_schedule
    popad
    popfd
    jmp dword ptr [admission_state+world_target]

.globl admission_schedule
admission_schedule:
    xor eax, eax
    mov edx, 1
    lock cmpxchg [admission_state+status], edx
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
    .byte 0x68
    .long load_scope
    push 0
    push 0
    call dword ptr [create_thread]
    test eax, eax
    jz schedule_failed
    push eax
    call dword ptr [close_handle]
    jmp restore_caller
schedule_failed:
    mov dword ptr [admission_state+status], 3
restore_caller:
    push ebx
    call dword ptr [set_last_error]
    fxrstor [esp]
    lea esp, [ebp-4]
    pop ebx
    pop ebp
busy:
    ret

load_scope:
    push esi
    push edi
    .byte 0x68
    .long kernel_name
    call dword ptr [get_module_handle]
    test eax, eax
    jz unavailable
    .byte 0x68
    .long load_name
    push eax
    call dword ptr [get_proc_address]
    test eax, eax
    jz unavailable
    mov edi, eax
    push 0xa00
    push 0
    .byte 0x68
    .long dll_name
    call edi
    test eax, eax
    jz unavailable
    mov esi, eax

    require_export first_name, first_export
    require_export next_name, next_export
    require_export primary_name, primary_export
    require_export fallback_name, fallback_export
    require_export matches_name, matches_export
    require_export retry_name, retry_export
    .byte 0x68
    .long configure_name
    push esi
    call dword ptr [get_proc_address]
    test eax, eax
    jz unavailable
    push dword ptr [admission_state+retry_target]
    push dword ptr [admission_state+fallback_target]
    push dword ptr [admission_state+primary_target]
    push dword ptr [admission_state+next_target]
    push dword ptr [admission_state+first_target]
    call eax
    add esp, 20
    call load_gather
    mov eax, 2
    jmp publish
unavailable:
    mov eax, 3
publish:
    xchg [admission_state+status], eax
    pop edi
    pop esi
    xor eax, eax
    ret 4

.globl queue_retry
queue_retry:
    pushfd
    push edx
    cmp dword ptr [admission_state+status], 2
    jne retry_stock
    mov edx, [esp+0xc]
    test edx, edx
    jz retry_stock
    test dword ptr [edx+0x50], 0x00800000
    jz retry_stock
    pop edx
    popfd
    jmp dword ptr [admission_state+retry_export]
retry_stock:
    pop edx
    popfd
    jmp dword ptr [admission_state+retry_target]

.globl queue_constructor
queue_constructor:
    mov [eax+0x1c], ebx
    mov [esi+0x18], eax
    mov eax, esi
    jmp dword ptr [admission_state+resume_constructor]

.globl queue_budget
queue_budget:
    mov eax, [edi+0x18]
    cmp byte ptr [eax+0x1c], 2
    jne budget_fallback
    mov byte ptr [eax+0x1c], 3
    cmp dword ptr [esp+0x18], 0xfa00
    jne budget_fallback
    mov byte ptr [eax+0x1c], 1
budget_fallback:
    xor edx, edx
    jmp dword ptr [admission_state+resume_budget]

.macro queue_slot stock, wide
    cmp byte ptr [ecx+0x1c], 1
    je 1f
    jmp dword ptr [admission_state+\stock]
1:
    jmp dword ptr [admission_state+\wide]
.endm

.globl queue_put
queue_put:
    queue_slot stock_put, wide_put

.globl queue_pop
queue_pop:
    queue_slot stock_pop, wide_pop

# The collector is optional. Its slot starts at the original call target.
load_gather:
    mov ecx, offset route_runtime_name
    call resolve_gather
    test eax, eax
    jnz publish_gather
    mov ecx, offset legacy_gather_dll_name
    call resolve_gather
    test eax, eax
    jz gather_done
publish_gather:
    xchg [admission_state+gather_target], eax
gather_done:
    ret

resolve_gather:
    push 0xa00
    push 0
    push ecx
    call edi
    test eax, eax
    jz gather_unavailable
    .byte 0x68
    .long gather_name
    push eax
    call dword ptr [get_proc_address]
gather_unavailable:
    ret

.globl gather_neighbors
gather_neighbors:
    jmp dword ptr [admission_state+gather_target]

route_runtime_name: .short 'S','i','m','s','3','U','I','H','D','R','o','u','t','e','.','d','l','l',0
legacy_gather_dll_name: .short 'S','i','m','s','3','U','I','H','D','R','o','u','t','e','G','a','t','h','e','r','N','a','t','i','v','e','.','d','l','l',0
gather_name: .asciz "RouteStandGatherFull"
kernel_name: .asciz "kernel32.dll"
load_name: .asciz "LoadLibraryExW"
dll_name: .short 'S','i','m','s','3','U','I','H','D','A','d','m','i','s','s','i','o','n','.','d','l','l',0
first_name: .asciz "SplitFirstRegion"
next_name: .asciz "SplitNextRegion"
primary_name: .asciz "SplitPlannerScope"
fallback_name: .asciz "SplitFallbackScope"
matches_name: .asciz "PrimaryScopeMatches"
configure_name: .asciz "ConfigureCombinedLocalRouting"
retry_name: .asciz "ScopedQueueRetry"

check_local_modes:
    cmp eax, 0x08010000
    je check_scope
    cmp eax, 0x20010000
    je check_scope
    cmp eax, 0x0001001f
    je check_scope
    cmp eax, 0x22010000
    je check_extended_readiness
    cmp eax, 0x0201001f
    jne original_gate
check_extended_readiness:
    cmp dword ptr [0x12c5000], 2
    jne original_gate
    cmp dword ptr [0x12c500c], 0
    je original_gate
    cmp dword ptr [0x12c5028], 0
    je original_gate
    jmp check_scope
