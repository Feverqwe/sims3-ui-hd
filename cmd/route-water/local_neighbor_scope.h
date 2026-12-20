// Private to the local transition loop. The prepared loader owns these slots.
enum {
    neighbor_loader_state = 0x12c5000,
    neighbor_writer_gate = 0x12c5044,
    neighbor_observer_enabled = 0x12c506c,
    neighbor_observer_thread = 0x12c5070,
    neighbor_candidate_scopes_ready = 0x12c5080,
};

typedef struct neighbor_capture neighbor_capture;
static _Thread_local neighbor_capture *neighbor_observation;
static neighbor_capture *volatile neighbor_native_observation;
static _Thread_local unsigned neighbor_request_depth;
static _Thread_local int neighbor_admitted;
static SRWLOCK neighbor_phase = SRWLOCK_INIT;
static DWORD neighbor_owner;
static unsigned neighbor_writers;
static int neighbor_invalidated;
static int neighbor_trace;
static unsigned neighbor_hits, neighbor_entries;
#ifdef SIMS3UIHD_LOCAL_NEIGHBOR_ORDER
static _Thread_local int neighbor_order_enabled;
static _Thread_local unsigned neighbor_order_pops;
static _Thread_local uint64_t neighbor_order_digest;

static void record_neighbor_pop(const local_searcher *searcher, const local_node *node)
{
    uint32_t rank;
    memcpy(&rank, &node->rank, sizeof(rank));
    const uint32_t fields[] = {node->x, node->z, node->key, rank, (node->flags >> 20) & 7u, searcher->inserted};
    for (unsigned index = 0; index < sizeof(fields) / sizeof(*fields); ++index)
        neighbor_order_digest = (neighbor_order_digest ^ fields[index]) * UINT64_C(1099511628211);
    ++neighbor_order_pops;
}
#endif

static int allocate_neighbor_samples(void);
static void report_neighbor_storage(void);
static void reset_neighbor_index(void);
static int check_neighbor_reads(void);

static void close_neighbor_observation(void)
{
    if (neighbor_observation) {
        *(volatile uint8_t *)(uintptr_t)neighbor_observer_enabled = 0;
        neighbor_native_observation = NULL;
    }
    neighbor_observation = NULL;
}

typedef struct {
    void *previous;
    EXCEPTION_DISPOSITION (LOCAL_CDECL *handler)(EXCEPTION_RECORD *, void *, CONTEXT *, void *);
    unsigned entered, held;
} neighbor_registration;

_Static_assert(sizeof(neighbor_registration) == 16, "x86 neighbor exception registration");

static void register_neighbor_cleanup(neighbor_registration *registration)
{
    __asm__ volatile ("movl %%fs:0,%0" : "=r"(registration->previous) :: "memory");
    __asm__ volatile ("movl %0,%%fs:0" :: "r"(registration) : "memory");
}

static void unregister_neighbor_cleanup(const neighbor_registration *registration)
{
    __asm__ volatile ("movl %0,%%fs:0" :: "r"(registration->previous) : "memory");
}

static void release_neighbor_phase(neighbor_registration *registration)
{
    registration->held = 0;
    ReleaseSRWLockExclusive(&neighbor_phase);
}

static EXCEPTION_DISPOSITION LOCAL_CDECL unwind_neighbor_capture(EXCEPTION_RECORD *exception,
    void *frame, CONTEXT *context, void *dispatcher)
{
    (void)context;
    (void)dispatcher;
    neighbor_registration *registration = frame;
    if (exception->ExceptionFlags & (EXCEPTION_UNWINDING | EXCEPTION_EXIT_UNWIND)) {
        close_neighbor_observation();
        neighbor_admitted = 0;
        if (registration->held)
            release_neighbor_phase(registration);
    }
    return ExceptionContinueSearch;
}

static void leave_neighbor_request(neighbor_registration *registration)
{
    if (!registration->entered)
        return;
    if (neighbor_request_depth == 1 && neighbor_owner == GetCurrentThreadId()) {
        close_neighbor_observation();
        neighbor_admitted = 0;
        neighbor_owner = 0;
    }
#ifdef SIMS3UIHD_LOCAL_NEIGHBOR_ORDER
    if (neighbor_request_depth == 1)
        neighbor_order_enabled = 0;
#endif
    --neighbor_request_depth;
    registration->entered = 0;
}

static __attribute__((used)) EXCEPTION_DISPOSITION LOCAL_CDECL unwind_neighbor_request(
    EXCEPTION_RECORD *exception, void *frame, CONTEXT *context, void *dispatcher)
{
    (void)context;
    (void)dispatcher;
    neighbor_registration *registration = frame;
    if (exception->ExceptionFlags & (EXCEPTION_UNWINDING | EXCEPTION_EXIT_UNWIND)) {
        if (!registration->held) {
            AcquireSRWLockExclusive(&neighbor_phase);
            registration->held = 1;
        }
        leave_neighbor_request(registration);
        release_neighbor_phase(registration);
    }
    return ExceptionContinueSearch;
}

LOCAL_EXPORT void LOCAL_CDECL RouteBeginNeighborWriter(void)
{
    AcquireSRWLockExclusive(&neighbor_phase);
    ++neighbor_writers;
    neighbor_invalidated = 1;
    ReleaseSRWLockExclusive(&neighbor_phase);
}

LOCAL_EXPORT void LOCAL_CDECL RouteEndNeighborWriter(void)
{
    AcquireSRWLockExclusive(&neighbor_phase);
    --neighbor_writers;
    ReleaseSRWLockExclusive(&neighbor_phase);
}

static EXCEPTION_DISPOSITION LOCAL_CDECL unwind_neighbor_writer(EXCEPTION_RECORD *exception,
    void *frame, CONTEXT *context, void *dispatcher)
{
    (void)context;
    (void)dispatcher;
    neighbor_registration *registration = frame;
    if (registration->entered && (exception->ExceptionFlags & (EXCEPTION_UNWINDING | EXCEPTION_EXIT_UNWIND))) {
        registration->entered = 0;
        RouteEndNeighborWriter();
    }
    return ExceptionContinueSearch;
}

static void begin_neighbor_writer(neighbor_registration *registration)
{
    registration->handler = unwind_neighbor_writer;
    registration->entered = 0;
    register_neighbor_cleanup(registration);
    RouteBeginNeighborWriter();
    registration->entered = 1;
}

static void end_neighbor_writer(neighbor_registration *registration)
{
    registration->entered = 0;
    RouteEndNeighborWriter();
    unregister_neighbor_cleanup(registration);
}

LOCAL_EXPORT uint8_t LOCAL_THISCALL RouteNeighborUpperRelink(void *manager, uint32_t low, uint32_t high)
{
    typedef uint8_t (LOCAL_THISCALL *relink_fn)(void *, uint32_t, uint32_t);
    neighbor_registration registration;
    begin_neighbor_writer(&registration);
    const uint8_t result = ((relink_fn)(uintptr_t)0x12c47f0)(manager, low, high);
    end_neighbor_writer(&registration);
    return result;
}

LOCAL_EXPORT void *LOCAL_THISCALL RouteObstacleInsert(void *cell, void *iterator, const void *value, int control)
{
    typedef void *(LOCAL_THISCALL *insert_fn)(void *, void *, const void *, int);
    neighbor_registration registration;
    begin_neighbor_writer(&registration);
    void *result = ((insert_fn)(uintptr_t)0x12c4024)(cell, iterator, value, control);
    end_neighbor_writer(&registration);
    return result;
}

LOCAL_EXPORT void *LOCAL_THISCALL RouteObstacleErase(void *cell, void *iterator, void *node, void *link)
{
    typedef void *(LOCAL_THISCALL *erase_fn)(void *, void *, void *, void *);
    neighbor_registration registration;
    begin_neighbor_writer(&registration);
    void *result = ((erase_fn)(uintptr_t)0x12c4054)(cell, iterator, node, link);
    end_neighbor_writer(&registration);
    return result;
}

LOCAL_EXPORT void LOCAL_THISCALL RouteFullLotEvent(void *lot, void *archive, int options)
{
    typedef void (LOCAL_THISCALL *lot_event_fn)(void *, void *, int);
    neighbor_registration registration;
    begin_neighbor_writer(&registration);
    ((lot_event_fn)(uintptr_t)0x12c4084)(lot, archive, options);
    end_neighbor_writer(&registration);
}

LOCAL_EXPORT void RouteNeighborRequestEntry(void);

static int neighbor_transfer(uintptr_t site, uint8_t opcode, uintptr_t target)
{
    const uint8_t *instruction = (const void *)site;
    uint32_t relative;
    memcpy(&relative, instruction + 1, sizeof(relative));
    return instruction[0] == opcode && site + 5 + relative == target;
}

static int check_neighbor_entries(void)
{
    static const struct {
        uintptr_t site, target;
    } writers[] = {
        {0x82b810, 0x12c47d0}, {0x62d530, 0x12c4780}, {0x62c1c0, 0x12c4797},
        {0xab1e60, 0x12c43e8}, {0x666a53, 0x12c4920}, {0x666b50, 0x12c4990},
    };
    static const uintptr_t entries[] = {
        (uintptr_t)RouteNeighborRequestEntry, (uintptr_t)RouteNeighborUpperRelink,
        (uintptr_t)RouteObstacleInsert, (uintptr_t)RouteObstacleErase,
        (uintptr_t)RouteFullLotEvent, (uintptr_t)RouteBeginNeighborWriter, (uintptr_t)RouteEndNeighborWriter
    };
    const volatile uintptr_t *slots = (const void *)(uintptr_t)0x12c5030;
    for (unsigned index = 0; index < 7; ++index) {
        if (*slots++ != entries[index])
            return 0;
        if (index == 4)
            ++slots; // The startup counter lies between the event and drain callbacks.
    }
    for (unsigned index = 0; index < sizeof(writers) / sizeof(*writers); ++index)
        if (!neighbor_transfer(writers[index].site, 0xe9, writers[index].target))
            return 0;
    return neighbor_transfer(0x82c7ad, 0xe8, 0x12c47b0) && check_neighbor_reads();
}

static int neighbor_manager_ready(const CRITICAL_SECTION *section)
{
    const uint8_t *manager = *(const uint8_t *const volatile *)(uintptr_t)0x11d9128;
    return manager && section == (const void *)(manager + 0x918) &&
        (uintptr_t)section->OwningThread == GetCurrentThreadId() && section->RecursionCount == 1 &&
        manager[0x974] == 1 && !manager[0x97a] && manager[0x97d] == 1 &&
        *(const uintptr_t *)(manager + 0x95c) && *(const uintptr_t *)(manager + 0x960);
}

static __attribute__((used,noinline)) void LOCAL_CDECL begin_neighbor_request(
    CRITICAL_SECTION *section, neighbor_registration *registration)
{
    registration->entered = 1;
    if (neighbor_request_depth++) {
        close_neighbor_observation();
        neighbor_admitted = 0;
        return;
    }
    if (!neighbor_manager_ready(section) || !TryAcquireSRWLockExclusive(&neighbor_phase))
        return;

    registration->held = 1;
#ifdef SIMS3UIHD_LOCAL_NEIGHBOR_ORDER
    neighbor_order_enabled = GetEnvironmentVariableW(L"SIMS3_STAND_NEIGHBOR_ORDER", NULL, 0) != 0;
    neighbor_order_pops = 0;
    neighbor_order_digest = UINT64_C(14695981039346656037);
#endif
    static int preparation;
    if (!preparation) {
        preparation = -1;
        if (GetEnvironmentVariableW(L"SIMS3_ROUTE_DISABLE_NEIGHBORS", NULL, 0) == 0 &&
            *(const volatile uint32_t *)(uintptr_t)neighbor_loader_state == 2 &&
            check_neighbor_entries() && allocate_neighbor_samples()) {
            preparation = 1;
            neighbor_trace = GetEnvironmentVariableW(L"SIMS3_STAND_NEIGHBOR_RELEASE", NULL, 0) != 0;
        }
    }

    if (preparation == 1 && !neighbor_owner && !neighbor_writers) {
        const LONG gate = InterlockedCompareExchange((volatile LONG *)(uintptr_t)neighbor_writer_gate, -1, 0);
        if (!gate || gate == -1) {
            reset_neighbor_index();
            neighbor_owner = GetCurrentThreadId();
            neighbor_invalidated = 0;
            neighbor_hits = neighbor_entries = 0;
            neighbor_admitted = 1;
        }
    }
    release_neighbor_phase(registration);
}

static __attribute__((used,noinline)) void LOCAL_CDECL end_neighbor_request(neighbor_registration *registration)
{
    AcquireSRWLockExclusive(&neighbor_phase);
    registration->held = 1;
    if (neighbor_trace && neighbor_request_depth == 1 && neighbor_owner == GetCurrentThreadId()) {
        printf("inner_neighbor_release entries=%u hits=%u invalidated=%d\n",
            neighbor_entries, neighbor_hits, neighbor_invalidated);
        report_neighbor_storage();
        fflush(stdout);
    }
#ifdef SIMS3UIHD_LOCAL_NEIGHBOR_ORDER
    if (neighbor_order_enabled && neighbor_request_depth == 1) {
        printf("inner_neighbor_order pops=%u digest=%016llx\n",
            neighbor_order_pops, (unsigned long long)neighbor_order_digest);
        fflush(stdout);
    }
#endif
    leave_neighbor_request(registration);
    release_neighbor_phase(registration);
}

#define NEIGHBOR_SAVE_CONTEXT \
    "pushfl; pushal; movl %esp,%ebx; pushl %fs:0x34; andl $-16,%esp; subl $512,%esp; fxsave (%esp);"
#define NEIGHBOR_RESTORE_CONTEXT \
    "fxrstor (%esp); movl -4(%ebx),%eax; movl %eax,%fs:0x34; movl %ebx,%esp; popal; popfl;"

static __attribute__((used)) const uintptr_t native_neighbor_request = 0x81b2a0;

LOCAL_EXPORT __attribute__((naked,noinline)) void RouteNeighborRequestEntry(void)
{
    __asm__ volatile (
        "pushl $0; pushl $0; pushl $_unwind_neighbor_request; pushl %fs:0; movl %esp,%fs:0;"
        NEIGHBOR_SAVE_CONTEXT
        "subl $8,%esp; leal 36(%ebx),%eax; pushl %eax; pushl %ebp;"
        "call _begin_neighbor_request; addl $16,%esp;"
        NEIGHBOR_RESTORE_CONTEXT
        "call *_native_neighbor_request;"
        NEIGHBOR_SAVE_CONTEXT
        "subl $12,%esp; leal 36(%ebx),%eax; pushl %eax;"
        "call _end_neighbor_request; addl $16,%esp;"
        NEIGHBOR_RESTORE_CONTEXT
        "popl %fs:0; leal 12(%esp),%esp; ret");
}

enum {
    candidate_clear_busy = 0x80000000u,
    candidate_clear_last_generation = 0x7fffffffu,
};

static volatile uint32_t candidate_clear_state;
static unsigned candidate_clear_depth;

static void begin_candidate_clear(void)
{
    AcquireSRWLockExclusive(&neighbor_phase);
    uint32_t generation = candidate_clear_state & candidate_clear_last_generation;
    if (generation != candidate_clear_last_generation)
        ++generation;
    candidate_clear_state = generation | candidate_clear_busy;
    ++candidate_clear_depth;
    ReleaseSRWLockExclusive(&neighbor_phase);
}

static void end_candidate_clear(int abandoned)
{
    AcquireSRWLockExclusive(&neighbor_phase);
    if (abandoned)
        candidate_clear_state = candidate_clear_last_generation | candidate_clear_busy;
    if (!--candidate_clear_depth)
        candidate_clear_state &= candidate_clear_last_generation;
    ReleaseSRWLockExclusive(&neighbor_phase);
}

static EXCEPTION_DISPOSITION LOCAL_CDECL unwind_candidate_clear(EXCEPTION_RECORD *exception,
    void *frame, CONTEXT *context, void *dispatcher)
{
    (void)context;
    (void)dispatcher;
    neighbor_registration *registration = frame;
    if (registration->entered && (exception->ExceptionFlags & (EXCEPTION_UNWINDING | EXCEPTION_EXIT_UNWIND))) {
        const DWORD last_error = GetLastError();
        registration->entered = 0;
        end_candidate_clear(1);
        SetLastError(last_error);
    }
    return ExceptionContinueSearch;
}

LOCAL_EXPORT uint32_t LOCAL_CDECL RouteStandCandidateClearState(void)
{
    return candidate_clear_state;
}

typedef void (LOCAL_THISCALL *candidate_clear_fn)(local_searcher *, uint32_t);

static void enter_candidate_clear(neighbor_registration *registration)
{
    register_neighbor_cleanup(registration);
    const DWORD last_error = GetLastError();
    begin_candidate_clear();
    registration->entered = 1;
    SetLastError(last_error);
}

static void leave_candidate_clear(neighbor_registration *registration)
{
    const DWORD last_error = GetLastError();
    registration->entered = 0;
    end_candidate_clear(0);
    unregister_neighbor_cleanup(registration);
    SetLastError(last_error);
}

static __attribute__((noinline)) void candidate_clear_through_scope(
    candidate_clear_fn clear, local_searcher *searcher, uint32_t release)
{
    neighbor_registration registration = {.handler = unwind_candidate_clear};
    enter_candidate_clear(&registration);
    clear(searcher, release);
    leave_candidate_clear(&registration);
}

static __attribute__((used)) uintptr_t candidate_reset_resume = 0x61e325;
static __attribute__((used)) uintptr_t candidate_pool_resume = 0x635b75;

static __attribute__((naked,noinline)) void LOCAL_THISCALL resume_candidate_reset(
    local_searcher *searcher, uint32_t release)
{
    __asm__ volatile ("pushl %ebx; movl 8(%esp),%ebx; jmp *_candidate_reset_resume");
}

static __attribute__((naked,noinline)) void LOCAL_THISCALL resume_candidate_pool(void *world, uint32_t recreate)
{
    __asm__ volatile ("subl $0x54,%esp; pushl %ebx; pushl %ebp; jmp *_candidate_pool_resume");
}

LOCAL_EXPORT void LOCAL_THISCALL RouteStandCandidateReset(local_searcher *searcher, uint32_t release)
{
    candidate_clear_through_scope(resume_candidate_reset,searcher,release);
}

LOCAL_EXPORT void LOCAL_THISCALL RouteStandCandidatePool(void *world, uint32_t recreate)
{
    neighbor_registration registration = {.handler = unwind_candidate_clear};
    enter_candidate_clear(&registration);
    resume_candidate_pool(world,recreate);
    leave_candidate_clear(&registration);
}

LOCAL_EXPORT void *LOCAL_THISCALL RouteStandCandidateDelete(local_searcher *searcher, uint32_t release)
{
    typedef void *(LOCAL_THISCALL *candidate_delete_fn)(local_searcher *, uint32_t);
    neighbor_registration registration = {.handler = unwind_candidate_clear};
    enter_candidate_clear(&registration);
    void *result = ((candidate_delete_fn)(uintptr_t)0x61eb20)(searcher,release);
    leave_candidate_clear(&registration);
    return result;
}
