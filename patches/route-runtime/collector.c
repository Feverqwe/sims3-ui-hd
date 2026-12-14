//go:build windows && 386 && cgo && routewaterlocal

#include <stddef.h>
#include <stdint.h>

#if defined(SIMS3UIHD_WATER_DEBUG) || defined(SIMS3UIHD_LOCAL_TIMING)
#include <windows.h>
#include <stdio.h>
#endif
#ifdef SIMS3UIHD_WATER_DEBUG
#include <stdlib.h>
#include <wchar.h>
#endif

#define LOCAL_THISCALL __attribute__((thiscall))
#define LOCAL_CDECL __attribute__((cdecl))
#ifdef _WIN32
#define LOCAL_EXPORT __declspec(dllexport)
#else
#define LOCAL_EXPORT
#endif

typedef struct local_node local_node;
typedef struct local_parent_record local_parent_record;
typedef struct local_candidate local_candidate;

struct local_node {
    void *const *methods;
    uint16_t references;
    uint8_t reserved[0x12];
    local_node *predecessor;
    local_parent_record *parent;
    float cost, rank;
    union {
        struct { uint32_t x, z; };
        struct { float position_x, position_z; };
    };
    uint32_t flags, key;
    local_node *previous, *next;
    uint32_t reserved_result;
    float goal_score;
    uint32_t goal_index;
};

typedef struct {
    local_node *head, *tail, *sentinel;
} local_bucket;

typedef struct {
    uint32_t reserved;
    local_bucket *buckets;
    uint32_t counters[3];
    int32_t first, last;
} local_queue;

typedef struct {
    uint8_t reserved[0x18];
    local_queue *queue;
    uint32_t result[2];
    uint32_t inserted;
    local_candidate *candidate_buckets[10007];
    local_candidate *candidate_end;
} local_searcher;

typedef struct {
    uintptr_t saved_base, return_address;
    void *context, *sources, *target;
    float tolerance;
} local_arguments;

struct local_parent_record {
    uint8_t reserved[8];
    void *cell_data;
    uint8_t before_kind[0x10];
    uint8_t kind;
    uint8_t before_flags[3];
    uint32_t flags;
    uint8_t before_node[0x14];
    local_node *node;
};

typedef struct {
    void *const *methods;
    uint32_t references;
} local_candidate_owner;

struct local_candidate {
    uint8_t reserved[0x24];
    local_candidate_owner owner;
    const void *hash_next;
    uint32_t hash_position, hash_identity;
    local_node *node;
};

typedef struct {
    local_candidate **begin, **end, **capacity;
    uintptr_t allocator;
} local_neighbor_vector;

typedef struct {
    void *const *methods;
    uint32_t fields[7];
    uint32_t flags;
} local_cell;

typedef struct {
    local_cell *begin, *end, *capacity;
    uintptr_t allocator;
} local_cell_vector;

typedef struct {
    uint32_t *begin, *end, *capacity;
    uintptr_t allocator;
} local_direction_vector;

typedef struct {
    uint8_t reserved[0x18];
    uint32_t limit;
    uint8_t before_vectors[4];
    local_neighbor_vector neighbors;
    local_cell_vector temporary_points;
    local_direction_vector geometry;
} local_frame;

_Static_assert(offsetof(local_node, references) == 4 && offsetof(local_node, predecessor) == 0x18 &&
    offsetof(local_node, parent) == 0x1c && offsetof(local_node, cost) == 0x20 && offsetof(local_node, rank) == 0x24 &&
    offsetof(local_node, x) == 0x28 && offsetof(local_node, flags) == 0x30 &&
    offsetof(local_node, goal_score) == 0x44, "Unexpected local node layout");
_Static_assert(offsetof(local_queue, first) == 0x14 && sizeof(local_bucket) == 12, "Unexpected local queue layout");
_Static_assert(offsetof(local_searcher, queue) == 0x18 && offsetof(local_searcher, inserted) == 0x24,
    "Unexpected local searcher layout");
_Static_assert(offsetof(local_searcher, candidate_buckets) == 0x28 &&
    offsetof(local_searcher, candidate_end) == 0x9c84 && offsetof(local_candidate, hash_next) == 0x2c,
    "Unexpected local candidate hash layout");
_Static_assert(offsetof(local_arguments, tolerance) == 0x14 && offsetof(local_frame, neighbors) == 0x20 &&
    offsetof(local_frame, temporary_points) == 0x30 && offsetof(local_frame, geometry) == 0x40,
    "Unexpected local search frame layout");
_Static_assert(offsetof(local_parent_record, node) == 0x38 && offsetof(local_candidate, owner) == 0x24 &&
    offsetof(local_candidate, node) == 0x38, "Unexpected local parent candidate layout");
_Static_assert(offsetof(local_parent_record, kind) == 0x1c && offsetof(local_parent_record, flags) == 0x20 &&
    sizeof(local_cell) == 0x24, "Unexpected local cell layout");

typedef void (LOCAL_THISCALL *local_destroy_fn)(local_node *, uint32_t);
typedef uint8_t (LOCAL_THISCALL *local_test_fn)(local_node *);
typedef local_node *(LOCAL_THISCALL *local_node_method)(local_node *);
typedef void (LOCAL_THISCALL *local_expand_fn)(local_node *, void *, local_searcher *);
typedef void (LOCAL_THISCALL *local_clear_fn)(local_neighbor_vector *, local_candidate **, local_candidate **);
typedef void (LOCAL_THISCALL *local_neighbors_fn)(local_parent_record *, local_searcher *,
    local_neighbor_vector *, void *, void *);
typedef void (LOCAL_THISCALL *local_relax_fn)(local_searcher *, void *, local_node *, local_node *);
typedef void (LOCAL_THISCALL *local_reset_fn)(local_node *);
typedef long double (LOCAL_THISCALL *local_edge_fn)(local_node *, void *, local_node *, const void *,
    float, float, float *, float *, uint32_t);
typedef long double (LOCAL_THISCALL *local_rank_fn)(void *, float, float, float, float, const void *);
typedef void (LOCAL_THISCALL *local_enqueue_fn)(local_queue *, local_node *);
typedef void (LOCAL_THISCALL *local_dispose_owner_fn)(local_candidate_owner *, uint32_t);
typedef void (LOCAL_THISCALL *local_dispose_cell_fn)(local_cell *, uint32_t);
typedef void (LOCAL_THISCALL *local_project_fn)(local_parent_record *, local_parent_record *,
    local_cell *, local_direction_vector *, uint32_t, uint32_t, uint32_t);
typedef void (LOCAL_THISCALL *local_walk_links_fn)(local_parent_record *, local_parent_record *,
    local_cell *, local_direction_vector *, uint32_t, uint32_t, uint32_t, uint32_t, uint32_t);
typedef void (LOCAL_THISCALL *local_append_neighbors_fn)(local_parent_record *, local_cell *,
    local_neighbor_vector *, local_cell_vector *, local_searcher *, uint32_t, uint32_t, uint32_t);
typedef void (LOCAL_THISCALL *local_copy_cell_fn)(local_cell *, const local_cell *);
typedef void (LOCAL_THISCALL *local_grow_cells_fn)(local_cell_vector *, local_cell *, const local_cell *);
typedef void (LOCAL_THISCALL *local_link_cell_fn)(const local_cell *, uint32_t, local_cell *);
typedef local_candidate *(LOCAL_THISCALL *local_candidate_fn)(local_searcher *, const local_cell *);
typedef void (LOCAL_THISCALL *local_grow_neighbors_fn)(local_neighbor_vector *, local_candidate **, local_candidate **);

#ifdef SIMS3UIHD_LOCAL_TIMING
enum local_phase {
    local_loop, local_projection, local_links, local_append, local_relaxation, local_expansion,
    local_phase_count
};

// The standalone profiling host runs one route on one thread per process.
static struct {
    uint32_t calls, next, random, samples;
    int64_t ticks;
} local_measurements[local_phase_count];

static int64_t local_counter(void)
{
    LARGE_INTEGER time;
    QueryPerformanceCounter(&time);
    return time.QuadPart;
}

static int64_t local_clock(void)
{
    uint32_t low, high;
    __asm__ volatile ("lfence; rdtsc; lfence" : "=a"(low), "=d"(high) : : "memory");
    return (uint64_t)high << 32 | low;
}

static int64_t begin_local_sample(enum local_phase phase)
{
    uint32_t call = ++local_measurements[phase].calls;
    if (phase != local_loop) {
        if (call < local_measurements[phase].next)
            return 0;
        uint32_t random = local_measurements[phase].random;
        if (!random)
            random = (uint32_t)local_clock() ^ (9127u + (uint32_t)phase);
        random = random * 1664525u + 1013904223u;
        local_measurements[phase].random = random;
        local_measurements[phase].next = call + 64 + (random >> 25);
    }
    return local_clock();
}

static void end_local_sample(enum local_phase phase, int64_t start)
{
    if (start) {
        local_measurements[phase].ticks += local_clock() - start;
        ++local_measurements[phase].samples;
    }
}

LOCAL_EXPORT void LOCAL_CDECL RoutePrintLocalProfile(uint32_t sequence)
{
    static const char *names[] = {"loop", "projection", "links", "append", "relaxation", "expansion"};
    LARGE_INTEGER frequency;
    QueryPerformanceFrequency(&frequency);
    int64_t counter_start = local_counter();
    int64_t clock_start = local_clock();
    Sleep(32);
    int64_t clock_ticks = local_clock() - clock_start;
    int64_t counter_ticks = local_counter() - counter_start;
    int64_t clock_frequency = clock_ticks * frequency.QuadPart / counter_ticks;
    int64_t overhead = 0;
    for (unsigned i = 0; i < 2048; ++i) {
        int64_t start = local_clock();
        overhead += local_clock() - start;
    }
    printf("local_profile_clock sequence=%u frequency=%lld overhead_ticks=%lld overhead_samples=2048\n",
        sequence, (long long)clock_frequency, (long long)overhead);
    for (unsigned phase = 0; phase < local_phase_count; ++phase) {
        printf("local_profile_phase sequence=%u phase=%s calls=%u samples=%u ticks=%lld\n",
            sequence, names[phase], local_measurements[phase].calls, local_measurements[phase].samples,
            (long long)local_measurements[phase].ticks);
    }
    fflush(stdout);
}

#define LOCAL_TIME_CALL(phase, call) do { \
    const int64_t began = begin_local_sample(phase); \
    call; \
    end_local_sample(phase, began); \
} while (0)
#else
#define LOCAL_TIME_CALL(phase, call) (call)
#endif

static int local_relax_has_no_effect(const local_node *node)
{
    const uint32_t flags = node->flags;
    const volatile uint32_t *generation = (const void *)(uintptr_t)0x11580c4;
    // The generation check comes first in the stock function and can reset the node.
    // With a current generation, a settled node takes the side-effect-free return.
    return (flags & 0x200000) && (uint16_t)flags == (uint16_t)*generation;
}

#ifdef SIMS3UIHD_WATER_DEBUG
static _Thread_local FILE *local_loop_trace;
static _Thread_local uint32_t local_direction_counts[3];
static _Thread_local uint64_t local_direction_digest;
static _Thread_local uint32_t local_inline_rank_calls;
static _Thread_local uint32_t local_inline_projection_calls;
static _Thread_local uint32_t local_storage_counts[3];
static _Thread_local uint64_t local_storage_digest;

LOCAL_EXPORT uint32_t LOCAL_CDECL RouteOpenLocalLoopTrace(const wchar_t *path)
{
    if (!path || local_loop_trace)
        return 0;
    local_loop_trace = _wfopen(path, L"wb");
    if (!local_loop_trace)
        return 0;
    if (fwrite("LF02", 4, 1, local_loop_trace) != 1) {
        fclose(local_loop_trace);
        local_loop_trace = NULL;
        return 0;
    }
    __builtin_memset(local_direction_counts, 0, sizeof(local_direction_counts));
    local_direction_digest = UINT64_C(14695981039346656037);
    local_inline_rank_calls = 0;
    local_inline_projection_calls = 0;
    __builtin_memset(local_storage_counts, 0, sizeof(local_storage_counts));
    local_storage_digest = UINT64_C(14695981039346656037);
    return 1;
}

LOCAL_EXPORT void LOCAL_CDECL RouteCloseLocalLoopTrace(void)
{
    if (local_loop_trace) {
        const uint32_t row[] = {8, local_direction_counts[0], local_inline_projection_calls, local_direction_counts[1],
            local_direction_counts[2], local_inline_rank_calls,
            (uint32_t)local_direction_digest, (uint32_t)(local_direction_digest >> 32)};
        const uint32_t storage[] = {11, local_storage_counts[0], 0, local_storage_counts[1],
            local_storage_counts[2], 0, (uint32_t)local_storage_digest, (uint32_t)(local_storage_digest >> 32)};
        if (fwrite(row, sizeof(row), 1, local_loop_trace) != 1 ||
            fwrite(storage, sizeof(storage), 1, local_loop_trace) != 1 || fclose(local_loop_trace) != 0)
            abort();
    }
    local_loop_trace = NULL;
}

static void record_local_directions(uint32_t operation, const uint32_t *values, uint32_t count)
{
    if (!local_loop_trace)
        return;
    ++local_direction_counts[operation];
    uint64_t hash = (local_direction_digest ^ operation) * UINT64_C(1099511628211);
    for (uint32_t i = 0; i < count; ++i)
        hash = (hash ^ values[i]) * UINT64_C(1099511628211);
    local_direction_digest = hash;
}

LOCAL_EXPORT void LOCAL_CDECL RouteRecordLocalDirection(uint32_t operation, const uint32_t *arguments)
{
    record_local_directions(operation, arguments + (operation == 2 ? 4 : 3), operation == 1 ? 5 : 3);
#ifdef SIMS3UIHD_LOCAL_OWN_PROJECTION
    if (local_loop_trace && operation == 1) {
        const local_cell *point = (const local_cell *)(uintptr_t)arguments[1];
        const local_direction_vector *directions = (const local_direction_vector *)(uintptr_t)arguments[2];
        // Stock initializes only the low ten flag bits before projecting the temporary point.
        const uint32_t state[] = {point->fields[1] != 0, point->fields[2] != 0, point->fields[3], point->fields[4],
            point->fields[5], point->fields[6], point->flags & 0x3ffu,
            ((uintptr_t)directions->end - (uintptr_t)directions->begin) / sizeof(uint32_t)};
        uint64_t hash = local_direction_digest;
        for (size_t i = 0; i < sizeof(state) / sizeof(state[0]); ++i)
            hash = (hash ^ state[i]) * UINT64_C(1099511628211);
        for (const uint32_t *direction = directions->begin; direction != directions->end; ++direction)
            hash = (hash ^ *direction) * UINT64_C(1099511628211);
        local_direction_digest = hash;
    }
#endif
}

#ifdef SIMS3UIHD_LOCAL_OWN_APPEND
static void record_local_append_direction(uint32_t first, uint32_t second, uint32_t direction)
{
    const uint32_t values[] = {first, second, direction};
    record_local_directions(2, values, 3);
}
#endif

LOCAL_EXPORT void LOCAL_CDECL RouteRecordLocalStorage(uint32_t operation, const uintptr_t *arguments)
{
    if (!local_loop_trace)
        return;
    uint32_t position, identity;
    if (operation == 2) {
        const local_candidate *candidate = *(local_candidate **)(arguments[1]);
        position = candidate ? candidate->hash_position : 0;
        identity = candidate ? candidate->hash_identity : 0;
    } else {
        const local_cell *cell = (const local_cell *)arguments[operation == 0 ? 0 : 1];
        position = cell->fields[5];
        identity = (uint8_t)cell->fields[6];
    }
    ++local_storage_counts[operation];
    uint64_t hash = (local_storage_digest ^ operation) * UINT64_C(1099511628211);
    hash = (hash ^ position) * UINT64_C(1099511628211);
    local_storage_digest = (hash ^ identity) * UINT64_C(1099511628211);
}

static void record_local_event(const local_node *node, uint32_t event, uint32_t value, uint32_t details)
{
    if (!local_loop_trace)
        return;
    const uint32_t row[] = {event, node ? (uintptr_t)node->methods : 0, node ? node->flags : 0,
        node ? node->key : 0, value, details, node ? node->x : 0, node ? node->z : 0};
    __attribute__((aligned(16))) unsigned char fp[512];
    __asm__ volatile ("fxsave %0" : "=m"(fp) : : "memory");
    const DWORD error = GetLastError();
    if (fwrite(row, sizeof(row), 1, local_loop_trace) != 1)
        abort();
    SetLastError(error);
    __asm__ volatile ("fxrstor %0" : : "m"(fp) : "memory",
        "xmm0", "xmm1", "xmm2", "xmm3", "xmm4", "xmm5", "xmm6", "xmm7",
        "st", "st(1)", "st(2)", "st(3)", "st(4)", "st(5)", "st(6)", "st(7)");
}

LOCAL_EXPORT void LOCAL_CDECL RouteRecordLocalLoop(const local_node *node, uint32_t event)
{
    uint32_t score = 0, index = 0;
    if (node && (event == 2 || event == 4)) {
        __builtin_memcpy(&score, &node->goal_score, sizeof(score));
        index = node->goal_index;
    }
    record_local_event(node, event, score, index);
}

static void record_local_relax(const local_node *node, const local_node *source, uint32_t skipped)
{
    if (!local_loop_trace)
        return;
    record_local_event(node, 5, local_relax_has_no_effect(node), skipped);
    RouteRecordLocalLoop(source, 6);
}

LOCAL_EXPORT void LOCAL_CDECL RouteRecordLocalRelax(const local_node *node, const local_node *source)
{
    record_local_relax(node, source, 0);
}

LOCAL_EXPORT void LOCAL_CDECL RouteRecordLocalGather(const local_parent_record *parent)
{
    RouteRecordLocalLoop(parent->node, 7);
}

LOCAL_EXPORT void LOCAL_CDECL RouteRecordLocalEnqueue(const local_node *node, uint32_t event)
{
    uint32_t cost, rank;
    __builtin_memcpy(&cost, &node->cost, sizeof(cost));
    __builtin_memcpy(&rank, &node->rank, sizeof(rank));
    record_local_event(node, event, cost, rank);
}
#else
#define RouteRecordLocalLoop(node, event) ((void)0)
#define record_local_relax(node, source, skipped) ((void)0)
#define record_local_append_direction(first, second, direction) ((void)0)
#endif

static void release_local_node(local_node *node)
{
    if (--node->references == 0) {
        node->references = 1;
        ((local_destroy_fn)node->methods[0])(node, 1);
    }
}

static local_node *replace_local_reference(local_node *old, local_node *next)
{
    if (old == next)
        return old;
    if (next)
        ++next->references;
    if (old)
        release_local_node(old);
    return next;
}

#ifdef SIMS3UIHD_LOCAL_OWN_RELAX
static int local_x87_below_or_unordered(long double left, long double right)
{
    uint8_t below;
    __asm__ volatile ("fcomi %%st(1), %%st; setb %0" : "=qm"(below) : "t"(left), "u"(right) : "cc");
    return below;
}

static int local_x87_above(long double left, long double right)
{
    uint8_t above;
    __asm__ volatile ("fcomi %%st(1), %%st; seta %0" : "=qm"(above) : "t"(left), "u"(right) : "cc");
    return above;
}

static float local_x87_float(float value)
{
    float rounded;
    __asm__ volatile ("flds %1; fstps %0" : "=m"(rounded) : "m"(value) : "st");
    return rounded;
}

#ifndef SIMS3UIHD_LOCAL_NATIVE_RANK
static long double local_distance_rank(float x, float z, const float target[2])
{
    long double distance;
    __asm__ volatile ("flds %1; fsubs %3; flds %2; fsubs %4;"
        "fmul %%st(0), %%st(0); fld %%st(1); fmulp %%st, %%st(2);"
        "faddp %%st, %%st(1); fsqrt"
        : "=t"(distance) : "m"(x), "m"(z), "m"(target[0]), "m"(target[1])
        : "st(1)", "st(2)");
    return distance;
}
#endif

static long double local_estimate_rank(local_searcher *searcher, void *context, const local_node *node, float cost)
{
    void *heuristic;
    __builtin_memcpy(&heuristic, (const uint8_t *)context + 0x48, sizeof(heuristic));
    local_rank_fn estimate = **(local_rank_fn *const *)heuristic;
    const float *target = (const void *)((const uint8_t *)searcher + 8);
    const float rounded_cost = local_x87_float(cost);
    const float z = local_x87_float(node->position_z);
    const float x = local_x87_float(node->position_x);
#ifndef SIMS3UIHD_LOCAL_NATIVE_RANK
    // This stock method computes only the distance to the target coordinates.
    if ((uintptr_t)estimate == 0x61ecd0) {
#ifdef SIMS3UIHD_WATER_DEBUG
        if (local_loop_trace)
            ++local_inline_rank_calls;
#endif
        return local_distance_rank(x, z, target);
    }
#endif
    const float level = (float)((int32_t)((node->flags >> 16) & 15) - 4);
    return estimate(heuristic, x, z, level, rounded_cost, target);
}

static void relax_local_neighbor(local_searcher *searcher, void *context, local_node *node, local_node *source)
{
    _Static_assert(__LDBL_MANT_DIG__ == 64, "Local edge scores require x87 extended precision");
    const volatile float *limit = (const void *)(uintptr_t)0x11580f4;
    const uint16_t generation = (uint16_t)*(const volatile uint32_t *)(uintptr_t)0x11580c4;
    if ((uint16_t)node->flags != generation) {
        ((local_reset_fn)node->methods[0x3c / 4])(node);
        __builtin_memcpy(&node->flags, &generation, sizeof(generation));
    }

    const uint32_t state = (node->flags >> 20) & 3;
    if (state > 1 || (state == 1 && !source))
        return;

    float x = 0, z = 0, queued_cost = 0;
    volatile double rounded_total = 0, rounded_rank = 0;
    if (source) {
        const uint32_t frozen = (node->flags >> 22) & 1;
        const float source_x = local_x87_float(source->position_x);
        const float source_z = local_x87_float(source->position_z);
        const long double edge = ((local_edge_fn)node->methods[0x30 / 4])(node, context, source,
            (const uint8_t *)searcher + 8, source_x, source_z, &x, &z, frozen);
        const float cost_limit = *limit;
        if (!local_x87_below_or_unordered(edge, cost_limit))
            return;

        const long double total = edge + source->cost;
        rounded_total = (double)total;
        if (state == 0) {
            if (!local_x87_below_or_unordered(total, cost_limit))
                return;
        } else {
            queued_cost = (float)total;
            const long double rank = local_estimate_rank(searcher, context, node, queued_cost) + rounded_total;
            rounded_rank = (double)rank;
            if (!local_x87_above(node->rank, rank))
                return;
        }
    }

    local_node *old = node->predecessor;
    if (old != source) {
        if (source)
            ++source->references;
        node->predecessor = source;
        if (old)
            release_local_node(old);
    }
    if (source && !(node->flags & 0x400000)) {
        node->position_x = x;
        node->position_z = z;
    }
    if (state == 0) {
        // Stock converts the saved double after releasing the old predecessor.
        const float cost = (float)rounded_total;
        node->cost = cost;
        const long double rank = local_estimate_rank(searcher, context, node, cost) + (double)cost;
        if (local_x87_above(rank, *limit))
            return;
        const uint32_t flags = node->flags;
        node->rank = (float)rank;
        node->flags = (flags & ~0x200000u) | 0x100000u;
        ((local_enqueue_fn)(uintptr_t)0x61df50)(searcher->queue, node);
        ++searcher->inserted;
    } else {
        node->rank = (float)rounded_rank;
        node->cost = queued_cost;
        ((local_enqueue_fn)(uintptr_t)0x61dfb0)(searcher->queue, node);
    }
}
#endif

static void advance_local_queue(local_queue *queue)
{
    const int32_t last = queue->last;
    if (last < 0)
        return;
    // take_local_node only calls this with a nonnegative first bucket.
    int32_t first = queue->first + 1;
    for (const local_bucket *bucket = &queue->buckets[first]; first <= last; ++first, ++bucket) {
        if (bucket->head != bucket->sentinel) {
            queue->first = first;
            return;
        }
    }
    queue->first = -1;
    queue->last = -1;
}

static local_node *take_local_node(local_searcher *searcher, local_node *current)
{
    local_queue *queue = searcher->queue;
    current = replace_local_reference(current, queue->buckets[queue->first].head);

    // Releasing the previous node can call engine code that changes the queue.
    queue = searcher->queue;
    if (queue->first >= 0) {
        local_bucket *bucket = &queue->buckets[queue->first];
        if (bucket->head != bucket->sentinel) {
            local_node *next = bucket->head->next;
            bucket->head = next;
            if (next != bucket->sentinel)
                next->previous = bucket->sentinel;
            else
                bucket->tail = bucket->sentinel;
        }
        if (bucket->head == bucket->sentinel)
            advance_local_queue(queue);
    }
    return current;
}

static int local_node_matches(local_node *node, uint32_t slot)
{
    const uintptr_t method = (uintptr_t)node->methods[slot / 4];
    if (method == 0x620d60)
        return 0;
    if (method == 0x7eaea0)
        return 1;
    return ((local_test_fn)method)(node) != 0;
}

static int local_goal_greater(const local_node *next, const local_node *best)
{
    uint8_t result;
    __asm__ volatile ("movss %1, %%xmm0; comiss %2, %%xmm0; seta %0"
                      : "=q"(result) : "m"(next->goal_score), "m"(best->goal_score) : "cc", "xmm0");
    return result;
}

static int local_goal_reached(const local_node *best, const local_arguments *arguments)
{
    uint32_t result;
    const float *negative_one = (const void *)(uintptr_t)0xfaa210;
    const float *epsilon = (const void *)(uintptr_t)0xfea55c;
    __asm__ volatile ("movss %1, %%xmm1; subss %2, %%xmm1;"
                      "movss %3, %%xmm0; mulss %%xmm1, %%xmm0; maxss %%xmm1, %%xmm0;"
                      "cmpless %4, %%xmm0; movd %%xmm0, %0"
                      : "=r"(result) : "m"(best->goal_score), "m"(arguments->tolerance),
                        "m"(*negative_one), "m"(*epsilon) : "xmm0", "xmm1");
    return result != 0;
}

static void release_local_candidate(local_candidate_owner *owner)
{
    if (--owner->references == 0) {
        owner->references = 1;
        ((local_dispose_owner_fn)owner->methods[0])(owner, 1);
    }
}

#ifdef SIMS3UIHD_LOCAL_OWN_PROJECTION
typedef uint8_t (LOCAL_THISCALL *local_convert_cell_fn)(const void *, uint32_t, local_cell *);
typedef void (LOCAL_THISCALL *local_grow_directions_fn)(local_direction_vector *, uint32_t *, const uint32_t *);

static void push_local_direction(local_direction_vector *directions, uint32_t direction)
{
    uint32_t *end = directions->end;
    if ((uintptr_t)end >= (uintptr_t)directions->capacity) {
        ((local_grow_directions_fn)(uintptr_t)0x8621c0)(directions, end, &direction);
        return;
    }
    directions->end = (uint32_t *)((uintptr_t)end + sizeof(*end));
    if (end)
        *end = direction;
}

static uint8_t local_projected_kind(uint8_t kind)
{
    const uint8_t *table = (const void *)(uintptr_t)0xfeea68;
    return kind ? table[4 * kind] : 0;
}

#ifdef SIMS3UIHD_LOCAL_PROJECTION_COPY
static void copy_projection_fields(local_cell *point, const void *source)
{
    // The destination is the stack point and the source is the current parent record.
    // Retain the engine's floating-point transfers, including their x87 effects.
    const uint8_t *bytes = source;
    __builtin_memcpy(point->fields, bytes + 4, 12);
    __asm__ volatile ("flds 0x10(%2); fstps %0; flds 0x14(%2); fstps %1"
        : "=m"(point->fields[3]), "=m"(point->fields[4]) : "r"(source) : "st", "memory");
    __builtin_memcpy((uint8_t *)point + 0x18, bytes + 0x18, 12);
}
#endif

static void project_known_local_cell(local_cell *point, const void *source, uint8_t kind)
{
    const uint32_t *directions = (const void *)(uintptr_t)0xfeebc0;
    if (point != source) {
#ifdef SIMS3UIHD_LOCAL_PROJECTION_COPY
        copy_projection_fields(point, source);
#else
        ((local_copy_cell_fn)(uintptr_t)0x61b7c0)(point, source);
#endif
    }
    point->fields[6] = kind;
    point->flags = (point->flags & ~0x300u) | ((directions[kind] & 3u) << 8);
#ifdef SIMS3UIHD_WATER_DEBUG
    if (local_loop_trace)
        ++local_inline_projection_calls;
#endif
}

static void project_local_direction(local_parent_record *source, local_cell *point,
    local_direction_vector *directions, uint32_t first, uint32_t second, uint32_t side)
{
    uint8_t kind = local_projected_kind(source->kind);
    if (!kind) {
        // Layout conversion and a transition to kind zero keep the engine path.
        ((local_project_fn)(uintptr_t)0x66b8d0)(source, source, point, directions, first, second, side);
        return;
    }
#ifdef SIMS3UIHD_WATER_DEBUG
    const uint32_t arguments[] = {first, second, side};
    record_local_directions(0, arguments, 3);
#endif
    directions->end = directions->begin;
    project_known_local_cell(point, source, kind);
    uint32_t direction = (source->flags >> 8) & 3u;
    push_local_direction(directions, direction);
    while (point->fields[1] && (direction == first || direction == second)) {
        direction = (point->flags >> 8) & 3u;
        kind = local_projected_kind((uint8_t)point->fields[6]);
        if (kind)
            project_known_local_cell(point, point, kind);
        else
            ((local_convert_cell_fn)(uintptr_t)0x66a220)(point, direction, point);
        push_local_direction(directions, direction);
    }
}
#endif

#ifndef SIMS3UIHD_CANDIDATE_BITS
#define SIMS3UIHD_CANDIDATE_BITS 14
#endif
enum { local_candidate_cache_size = 1u << SIMS3UIHD_CANDIDATE_BITS };

typedef struct {
    uint32_t position, identity, epoch;
    local_candidate *candidate;
} local_candidate_cache_entry;

typedef struct {
    uint32_t epoch;
    local_candidate_cache_entry *entries;
} local_candidate_cache;

#if defined(SIMS3UIHD_LOCAL_OWN_APPEND) && !defined(SIMS3UIHD_LOCAL_NATIVE_LOOKUP)
static _Thread_local uint32_t local_candidate_epoch;
static _Thread_local local_candidate_cache_entry local_candidate_entries[local_candidate_cache_size];
#endif

#ifdef SIMS3UIHD_LOCAL_OWN_APPEND
static void push_local_cell(local_cell_vector *points, const local_cell *point)
{
    local_cell *end = points->end;
    if ((uintptr_t)end >= (uintptr_t)points->capacity) {
        ((local_grow_cells_fn)(uintptr_t)0x66ae00)(points, end, point);
        return;
    }
    points->end = (void *)((uintptr_t)end + sizeof(*end));
    if (end)
        ((local_copy_cell_fn)(uintptr_t)0x669d80)(end, point);
}

static local_candidate *find_local_candidate(local_searcher *searcher, const local_cell *cell,
    const local_candidate_cache *cache)
{
#ifdef SIMS3UIHD_LOCAL_NATIVE_LOOKUP
    (void)cache;
    return ((local_candidate_fn)(uintptr_t)0x664590)(searcher, cell);
#else
    const uint32_t packed = cell->fields[5];
    const uint32_t *region = (const void *)(uintptr_t)cell->fields[0];
    const uint32_t position = (packed & 0x0fff0fffu) | ((packed >> 16) & 0xf000u);
    const uint32_t identity = (region[0x50 / 4] << 12) | ((packed >> 4) & 0xf00u) | (uint8_t)cell->fields[6];
    local_candidate_cache_entry *cached = NULL;
    if (cache->epoch) {
        const uint32_t mixed = position * UINT32_C(0x9e3779b1) + identity * UINT32_C(0x85ebca6b);
        const uint32_t index = mixed >> (32 - SIMS3UIHD_CANDIDATE_BITS);
        cached = &cache->entries[index];
        if (cached->epoch == cache->epoch && cached->position == position && cached->identity == identity)
            return cached->candidate;
    }

    local_candidate *entry = searcher->candidate_buckets[(position ^ identity) % 10007u];
    while (entry) {
        if (entry->hash_position == position && entry->hash_identity == identity) {
            if (entry == searcher->candidate_end)
                return NULL;
            if (cached)
                *cached = (local_candidate_cache_entry){position, identity, cache->epoch, entry};
            return entry;
        }
        const uint8_t *link = entry->hash_next;
        entry = link ? (local_candidate *)(link - offsetof(local_candidate, hash_next)) : NULL;
    }
    return NULL;
#endif
}

static void push_local_candidate(local_neighbor_vector *neighbors, local_searcher *searcher, const local_cell *cell,
    const local_candidate_cache *cache)
{
    local_candidate *entry = find_local_candidate(searcher, cell, cache);
    if (!entry)
        entry = ((local_candidate_fn)(uintptr_t)0x61c2c0)(searcher, cell);
    local_candidate **end = neighbors->end;
    const int has_capacity = (uintptr_t)end < (uintptr_t)neighbors->capacity;
    if (has_capacity && end && entry && entry->owner.references - 1u < UINT32_MAX - 1u) {
        // No callback observes the temporary references when a live entry fits in the vector.
        neighbors->end = (void *)((uintptr_t)end + sizeof(*end));
        *end = entry;
        ++entry->owner.references;
        return;
    }
    if (entry) {
        ++entry->owner.references;
        release_local_candidate(&entry->owner);
        ++entry->owner.references;
    }

    end = neighbors->end;
    if ((uintptr_t)end >= (uintptr_t)neighbors->capacity)
        ((local_grow_neighbors_fn)(uintptr_t)0x66af40)(neighbors, end, &entry);
    else {
        neighbors->end = (void *)((uintptr_t)end + sizeof(*end));
        if (end) {
            *end = entry;
            if (entry)
                ++entry->owner.references;
        }
    }
    if (entry)
        release_local_candidate(&entry->owner);
}

static void append_local_direction(local_neighbor_vector *neighbors, local_cell_vector *points,
    local_searcher *searcher, local_cell *point, uint32_t first, uint32_t second,
    const local_candidate_cache *cache)
{
    push_local_cell(points, point);
    while (points->begin != points->end) {
        local_cell *last = points->end - 1;
        local_cell cell;
        ((local_copy_cell_fn)(uintptr_t)0x669d80)(&cell, last);
        points->end = last;
        ((local_dispose_cell_fn)last->methods[0])(last, 0);

        const uint32_t *link = (const void *)(uintptr_t)cell.fields[2];
        const uint32_t kind = (uint8_t)cell.fields[6];
        if (link && kind < 21 && ((link[1] & 3) == 1 || !(link[1] & (1u << (kind + 3))))) {
            ((local_link_cell_fn)(uintptr_t)0x66a040)(&cell, first, point);
            push_local_cell(points, point);
            ((local_link_cell_fn)(uintptr_t)0x66a040)(&cell, second, point);
            push_local_cell(points, point);
        } else {
            push_local_candidate(neighbors, searcher, &cell, cache);
        }
    }
}
#endif

#ifdef SIMS3UIHD_LOCAL_OWN_LINK_WALK
static void walk_local_links(local_cell *point, local_direction_vector *directions, const uint8_t turns[4])
{
    const uint8_t *transitions = (const void *)(uintptr_t)0xfee518;
    while (directions->end != directions->begin) {
        const uint32_t *link = (const void *)(uintptr_t)point->fields[2];
        const uint32_t kind = (uint8_t)point->fields[6];
        if (!link || kind >= 21)
            return;

        const uint32_t flags = link[1];
        const int changes_level = (flags & 3) == 1;
        if (!changes_level && (flags & (1u << (kind + 3))))
            return;

        const uint32_t turn = directions->end[-1];
        if (turn < 4) {
            const uint32_t direction = turns[turn];
            // The input and output are the same cell. The same-level branch
            // replaces its kind and direction without copying the cell.
            if (!changes_level) {
                point->fields[6] = transitions[4 * (direction + 4 * kind)];
                point->flags = (point->flags & ~0x300u) | (direction << 8);
            } else {
                ((local_link_cell_fn)(uintptr_t)0x66a040)(point, direction, point);
            }
        }
        --directions->end;
    }
}
#endif


#include <emmintrin.h>

static uint32_t stage_float_bits(float value)
{
    uint32_t bits;
    __builtin_memcpy(&bits,&value,sizeof(bits));
    return bits;
}

#if defined(ROUTE_RELAX_BOUND_COUNT) || defined(ROUTE_RELAX_BOUND_AUDIT)
static _Thread_local uint64_t before_obstacles,nonempty_obstacles,unstable_reference;
#define COLLECTION_COUNT(field) (++field)
#else
#define COLLECTION_COUNT(field) ((void)0)
#endif

uint8_t LOCAL_THISCALL FocusedRouteCandidateHasType(const uintptr_t *, const uint32_t *, uint32_t);
int RouteType24HasKnownNegativeResult(const uintptr_t *);

static int archive_rank_rejected(local_searcher *searcher,void *context,local_node *node,local_node *source)
{
    const volatile uint32_t *generation=(const void *)(uintptr_t)0x11580c4;
    uint32_t flags=node->flags;
    if ((flags&0x300000u)!=0x100000u || (uint16_t)flags!=(uint16_t)*generation)
        return 0;
    // This restricts coverage only. Rejection still requires the complete
    // rank bound and every check before it.
    if (stage_float_bits(source->cost)<=stage_float_bits(node->cost))
        return 0;
    const local_parent_record *destination=node->parent;
    if (!destination || (uintptr_t)node->methods[0x30/4]!=0x61af80 ||
        (uintptr_t)source->methods[0x28/4]!=0x620d60)
        return 0;

    uint32_t weight,weight_key,context_key;
    __builtin_memcpy(&weight,(const uint8_t *)destination+0x10,4);
    __builtin_memcpy(&weight_key,(const uint8_t *)destination+0x1c,4);
    __builtin_memcpy(&context_key,(const uint8_t *)context+0x50,4);
    if ((weight_key>>8)!=context_key || weight>UINT32_C(0x46000000))
        return 0;
    void *heuristic;
    __builtin_memcpy(&heuristic,(const uint8_t *)context+0x48,sizeof(heuristic));
    if (!heuristic || (uintptr_t)**(local_rank_fn *const *)heuristic!=0x61ecd0)
        return 0;

    const float *goal=(const void *)((const uint8_t *)searcher+8);
    const uint32_t maximum=UINT32_C(0x46000000),abs_mask=UINT32_C(0x7fffffff);
    if (stage_float_bits(source->cost)>maximum || stage_float_bits(node->rank)>maximum ||
        (stage_float_bits(node->position_x)&abs_mask)>maximum ||
        (stage_float_bits(node->position_z)&abs_mask)>maximum ||
        (stage_float_bits(goal[0])&abs_mask)>maximum ||
        (stage_float_bits(goal[1])&abs_mask)>maximum)
        return 0;

    unsigned csr=_mm_getcsr();
    uint16_t x87;
    __asm__ volatile ("fnstcw %0":"=m"(x87));
    if ((csr&0xffc0u)!=0x1f80u || (x87&0x0e3fu)!=0x023fu)
        return 0;

    const double x=(double)node->position_x-goal[0],z=(double)node->position_z-goal[1];
    const double needed=(double)node->rank+0.015625-(double)source->cost;
    const int rejected=needed<0 || x*x+z*z>needed*needed;
    _mm_setcsr(csr);
    if (!rejected)
        return 0;

    // The evaluator may reuse or update both surface records.
    const local_parent_record *origin=source->parent;
    if (!origin)
        return 0;
    __builtin_memcpy(&weight,(const uint8_t *)origin+0x10,4);
    __builtin_memcpy(&weight_key,(const uint8_t *)origin+0x1c,4);
    if ((weight_key>>8)!=context_key || weight>maximum)
        return 0;

    COLLECTION_COUNT(before_obstacles);
    uint32_t refs;
    __builtin_memcpy(&refs,(const uint8_t *)origin+0x28,4);
    if (refs==0 || refs==UINT32_MAX) {
        COLLECTION_COUNT(unstable_reference);
        return 0;
    }

    const uint32_t *obstacles;
    __builtin_memcpy(&obstacles,(const uint8_t *)destination+0x0c,sizeof(obstacles));
    // Both obstacle dispatchers return immediately for this representation.
    if (!obstacles)
        return 1;
    if (obstacles[1]&3u) {
        COLLECTION_COUNT(nonempty_obstacles);
        return 0;
    }
    if ((obstacles[2]&1u) && !obstacles[3])
        return 1;

    const volatile uintptr_t *type_slot=(const void *)(uintptr_t)0x12c500c;
    int32_t target;
    __builtin_memcpy(&target,(const void *)(uintptr_t)0x66c28d,sizeof(target));
    if (*(const volatile uint8_t *)(uintptr_t)0x66c28c!=0xe8 ||
        target!=0x12c4060-0x66c291 ||
        *type_slot!=(uintptr_t)FocusedRouteCandidateHasType ||
        !RouteType24HasKnownNegativeResult((const uintptr_t *)obstacles)) {
        COLLECTION_COUNT(nonempty_obstacles);
        return 0;
    }
    return 1;
}

#if defined(ROUTE_RELAX_BOUND_COUNT) || defined(ROUTE_RELAX_BOUND_AUDIT)
#include <stdio.h>
#include <string.h>
static _Thread_local uint64_t bound_checks,bound_hits,bound_mismatches;
LOCAL_EXPORT void LOCAL_CDECL RouteReportNeighborGeometry(void)
{
    printf("relax_bound checks=%llu hits=%llu mismatches=%llu\n",
        (unsigned long long)bound_checks,(unsigned long long)bound_hits,(unsigned long long)bound_mismatches);
    printf("relax_collection before=%llu obstacle_fallback=%llu reference_fallback=%llu\n",
        (unsigned long long)before_obstacles,(unsigned long long)nonempty_obstacles,
        (unsigned long long)unstable_reference);
    fflush(stdout);
}
#define BOUND_COUNT(field) (++field)
#else
#define BOUND_COUNT(field) ((void)0)
#endif

static void bounded_native_relax(local_searcher *searcher,void *context,local_node *node,local_node *source)
{
    BOUND_COUNT(bound_checks);
    if (!archive_rank_rejected(searcher,context,node,source)) {
        ((local_relax_fn)(uintptr_t)0x61e030)(searcher,context,node,source);
        return;
    }
    BOUND_COUNT(bound_hits);
#ifdef ROUTE_RELAX_BOUND_AUDIT
    uint8_t node_bytes[sizeof(*node)],source_bytes[sizeof(*source)],parent_bytes[sizeof(*node->parent)];
    local_queue *queue=searcher->queue;
    local_parent_record *parent=node->parent;
    uint8_t queue_bytes[sizeof(*queue)];
    uint32_t inserted=searcher->inserted;
    memcpy(node_bytes,node,sizeof(node_bytes));
    memcpy(source_bytes,source,sizeof(source_bytes));
    memcpy(parent_bytes,parent,sizeof(parent_bytes));
    memcpy(queue_bytes,queue,sizeof(queue_bytes));
    const unsigned csr_before=_mm_getcsr();
    uint16_t x87_before,x87_after;
    __asm__ volatile ("fnstsw %0":"=m"(x87_before));
    ((local_relax_fn)(uintptr_t)0x61e030)(searcher,context,node,source);
    __asm__ volatile ("fnstsw %0":"=m"(x87_after));
    const unsigned csr_after=_mm_getcsr();
    bound_mismatches+=memcmp(node_bytes,node,sizeof(node_bytes)) ||
        memcmp(source_bytes,source,sizeof(source_bytes)) ||
        memcmp(parent_bytes,parent,sizeof(parent_bytes)) ||
        searcher->queue!=queue || searcher->inserted!=inserted ||
        memcmp(queue_bytes,queue,sizeof(queue_bytes)) ||
        csr_before!=csr_after || ((x87_before^x87_after)&0x3fu)!=0;
#endif
}


static inline void stand_collect_neighbors(local_parent_record *parent, local_searcher *searcher,
    local_neighbor_vector *neighbors, local_direction_vector *directions, local_cell_vector *points,
    int replace_append)
{
    ((local_clear_fn)(uintptr_t)0x61bce0)(neighbors, neighbors->begin, neighbors->end);
    neighbors->end = neighbors->begin;
    if (parent->cell_data || parent->kind) {
        static const uint8_t sides[][4] = {{0, 1, 2, 3}, {1, 3, 0, 2}, {2, 3, 0, 1}, {0, 2, 1, 3}};
        static const uint8_t walks[][4] = {{2, 3, 0, 1}, {1, 0, 3, 2}};
        local_cell point = {0};
        for (uint32_t direction = 0; direction < 4; ++direction) {
            directions->end = directions->begin;
            local_cell *last = points->end;
            for (local_cell *old = points->begin; (uintptr_t)old < (uintptr_t)last; ++old)
                ((local_dispose_cell_fn)old->methods[0])(old, 0);
            points->end = points->begin;

            point = (local_cell){
                (const void *)(uintptr_t)0x107396c,
                {0, 0, 0, 0, 0, 0x4000, 0},
                point.flags & ~0x3ffu,
            };
            const uint8_t *side = sides[direction], *walk = walks[direction & 1];
#ifdef SIMS3UIHD_LOCAL_OWN_PROJECTION
            LOCAL_TIME_CALL(local_projection, project_local_direction(parent, &point, directions,
                side[0], side[1], direction));
#else
            LOCAL_TIME_CALL(local_projection, ((local_project_fn)(uintptr_t)0x66b8d0)(parent, parent, &point,
                directions, side[0], side[1], direction));
#endif
#ifdef SIMS3UIHD_LOCAL_OWN_LINK_WALK
            LOCAL_TIME_CALL(local_links, walk_local_links(&point, directions, walk));
#else
            LOCAL_TIME_CALL(local_links, ((local_walk_links_fn)(uintptr_t)0x66ac60)(parent, parent, &point,
                directions, walk[0], walk[1], walk[2], walk[3], direction));
#endif
#ifdef SIMS3UIHD_LOCAL_OWN_APPEND
            record_local_append_direction(side[2], side[3], direction);
            if (replace_append) {
                const local_candidate_cache cache={0};
                append_local_direction(neighbors, points, searcher, &point, side[2], side[3], &cache);
            } else {
                ((local_append_neighbors_fn)(uintptr_t)0x66b6e0)(parent, &point, neighbors, points, searcher, side[2], side[3], direction);
            }
#else
            LOCAL_TIME_CALL(local_append, ((local_append_neighbors_fn)(uintptr_t)0x66b6e0)(parent, &point,
                neighbors, points, searcher, side[2], side[3], direction));
#endif
        }
    }
}

LOCAL_EXPORT void LOCAL_THISCALL RouteStandGatherRelay(local_parent_record *parent,
    local_searcher *searcher, local_neighbor_vector *neighbors, local_direction_vector *directions,
    local_cell_vector *points)
{
    ((local_neighbors_fn)(uintptr_t)0x66b9c0)(parent, searcher, neighbors, directions, points);
}

LOCAL_EXPORT void LOCAL_THISCALL RouteStandGatherProjection(local_parent_record *parent,
    local_searcher *searcher, local_neighbor_vector *neighbors, local_direction_vector *directions,
    local_cell_vector *points)
{
    stand_collect_neighbors(parent,searcher,neighbors,directions,points,0);
}

LOCAL_EXPORT void LOCAL_THISCALL RouteStandGatherFull(local_parent_record *parent,
    local_searcher *searcher, local_neighbor_vector *neighbors, local_direction_vector *directions,
    local_cell_vector *points)
{
    stand_collect_neighbors(parent,searcher,neighbors,directions,points,1);
}
