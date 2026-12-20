#include "world-arena-replay.h"
#include "world-replay-startup.h"
#include "admission-startup-writers.h"
#include <windows.h>
#include <stddef.h>
#include <stdlib.h>
#include <string.h>
#include <xmmintrin.h>
#include <intrin.h>

typedef struct {
    uint32_t address;
    unsigned char *bytes;
} ReplayRecord;

_Static_assert(sizeof(void *) == 4, "Windows x86 arena addresses");
_Static_assert(sizeof(ReplaySlab) == 8 && sizeof(ReplayStep) == 20, "workbench replay ABI");
_Static_assert(sizeof(ReplayScene) == 56, "workbench scene replay ABI");

int CollisionTryCommit(volatile LONG64 *state, uint64_t stamp);
int CollisionEndCommit(volatile LONG64 *state, uint64_t stamp);
uint64_t CollisionReadStamp(volatile LONG64 *state);

static uint32_t read_word(const unsigned char *at)
{
    uint32_t value;
    memcpy(&value, at, sizeof(value));
    return value;
}

static int find_slab(const ReplaySlab *slabs, const unsigned *sorted, unsigned count, uint32_t address)
{
    unsigned left = 0;
    unsigned right = count;
    while (left < right) {
        unsigned middle = left + (right - left) / 2;
        if (slabs[sorted[middle]].address > address)
            right = middle;
        else
            left = middle + 1;
    }
    return left == 0 ? -1 : (int)sorted[left - 1];
}

static int sort_slabs(const ReplaySlab *slabs, unsigned slab_count, unsigned *sorted)
{
    for (unsigned i = 0; i < slab_count; ++i) {
        if (!slabs[i].records || slabs[i].address == 0 || slabs[i].address % sizeof(uint32_t) ||
            slabs[i].address > UINT32_MAX - SLAB_RECORD_BYTES)
            return 0;
        unsigned at = i;
        while (at > 0 && slabs[sorted[at - 1]].address > slabs[i].address) {
            sorted[at] = sorted[at - 1];
            --at;
        }
        sorted[at] = i;
    }
    for (unsigned i = 1; i < slab_count; ++i) {
        if (slabs[sorted[i]].address - slabs[sorted[i - 1]].address < SLAB_RECORD_BYTES)
            return 0;
    }
    return 1;
}

/* Apply a recorded failure to the arena supplied by the caller. Rejection leaves it unchanged. */
__declspec(dllexport) int WorldReplayApply(const ReplaySlab *slabs, unsigned slab_count,
    const ReplayStep *steps, unsigned step_count, const int32_t *reference_order, uint32_t *head)
{
    if (!slabs || !steps || !reference_order || !head || slab_count == 0 || slab_count > MAX_SLABS ||
        step_count != slab_count * RECORDS_PER_SLAB)
        return 0;

    unsigned sorted[MAX_SLABS];
    if (!sort_slabs(slabs, slab_count, sorted))
        return 0;

    size_t refs_size = step_count * sizeof(ReplayRecord);
    size_t seen_size = (step_count + 7) / 8;
    ReplayRecord *order = malloc(refs_size + seen_size);
    if (!order)
        return 0;
    unsigned char *seen = (unsigned char *)order + refs_size;
    memset(seen, 0, seen_size);

    uint32_t address = *head;
    int slab = -1;
    int result = 1;
    for (unsigned i = 0; i < step_count; ++i) {
        if (slab < 0 || address - slabs[slab].address >= SLAB_RECORD_BYTES)
            slab = find_slab(slabs, sorted, slab_count, address);
        if (slab < 0) {
            result = 0;
            break;
        }
        uint32_t offset = address - slabs[slab].address;
        uint32_t position = steps[i].input_position & ~COPY_PAYLOAD;
        if (offset >= SLAB_RECORD_BYTES || offset % RECORD_SIZE || position >= step_count ||
            (seen[position >> 3] & (1u << (position & 7)))) {
            result = 0;
            break;
        }
        seen[position >> 3] |= (unsigned char)(1u << (position & 7));
        if (reference_order[i] != slab * RECORDS_PER_SLAB + (int32_t)(offset / RECORD_SIZE))
            result = 2;
        order[i].address = address;
        order[i].bytes = slabs[slab].records + offset;
        memcpy(&address, order[i].bytes + LINK_OFFSET, sizeof(address));
    }

    /* A repeated node would create a cycle and leave a non-null link after the full traversal. */
    if (address != 0)
        result = 0;
    if (result != 0) {
        for (unsigned i = 0; i < step_count; ++i) {
            unsigned char *record = order[steps[i].input_position & ~COPY_PAYLOAD].bytes;
            uint32_t next = 0;
            if (i + 1 < step_count)
                next = order[steps[i + 1].input_position & ~COPY_PAYLOAD].address;
            if (steps[i].input_position & COPY_PAYLOAD) {
                memcpy(record, steps[i].payload, LINK_OFFSET);
                memcpy(record + 16, steps[i].payload + LINK_OFFSET, sizeof(uint32_t));
            }
            memcpy(record + LINK_OFFSET, &next, sizeof(next));
        }
        *head = order[steps[0].input_position & ~COPY_PAYLOAD].address;
    }
    free(order);
    return result;
}

static int owns_scene(const ReplayScene *scene)
{
    const unsigned char *manager = (const unsigned char *)(uintptr_t)*scene->manager_slot;
    if (!manager || scene->graph != manager + 0x54 || read_word(manager + 0x924) != GetCurrentThreadId() ||
        (int32_t)read_word(manager + 0x920) <= 0)
        return 0;
    const unsigned char *region = (const unsigned char *)(uintptr_t)read_word(manager + 0x960);
    return region && scene->workspace == region + 0x18 && scene->graph == (const void *)(uintptr_t)read_word(region + 0x10) &&
        scene->map == (const void *)(uintptr_t)read_word(region + 0x14);
}

static int same_workspace(const ReplayScene *scene)
{
    const unsigned char *workspace = scene->workspace;
    return scene->visit_bytes > 0 && scene->visit_bytes <= (1u << 20) && read_word(workspace + 8) == scene->visit_bytes &&
        read_word(workspace + 0x10) && !memcmp(workspace, scene->recorded_workspace, 0x20) &&
        !memcmp(workspace + 0x24, scene->recorded_workspace + 0x24, 0x70 - 0x24);
}

static int has_recordable_options(const unsigned char *options)
{
    /* A populated edge-override tree can read a vertex field otherwise used as scratch. */
    return read_word(options) == 0x20 && read_word(options + 0xa0) == 0 && read_word(options + 0x24) == 0;
}

static int has_prepared_world_options(const unsigned char *options)
{
    return read_word(options) == 0x1a0 && read_word(options + 0x24) == 0 && read_word(options + 0xa0) == 0;
}

static unsigned bind_slabs(const unsigned char *workspace, ReplaySlab *slabs, unsigned limit, const uint32_t *recorded)
{
    uint32_t sentinel = (uint32_t)(uintptr_t)(workspace + 0x14);
    uint32_t previous = sentinel;
    uint32_t slab = read_word(workspace + 0x14);
    unsigned count = 0;
    while (slab != sentinel && count < limit) {
        if (slab == 0 || slab > UINT32_MAX - 8 || (recorded && slab + 8 != recorded[count]))
            return 0;
        unsigned char *memory = (unsigned char *)(uintptr_t)slab;
        if (read_word(memory + 4) != previous)
            return 0;
        slabs[count].address = slab + 8;
        slabs[count].records = memory + 8;
        ++count;
        previous = slab;
        slab = read_word(memory);
    }
    return slab == sentinel && read_word(workspace + 0x18) == previous ? count : 0;
}

static int publish_scene(const ReplayScene *scene, const ReplayStep *steps, unsigned step_count,
                         const int32_t *reference_order, uint64_t written_options)
{
    if (!owns_scene(scene) || !has_recordable_options(scene->options) || !same_workspace(scene) ||
        read_word(scene->output_options + 0x24) != 0 ||
        scene->slab_count == 0 || scene->slab_count > MAX_SLABS)
        return 0;
    unsigned char *workspace = scene->workspace;
    unsigned char *visits = (unsigned char *)(uintptr_t)read_word(workspace + 0x10);
    ReplaySlab slabs[MAX_SLABS];
    if (bind_slabs(workspace, slabs, scene->slab_count, scene->recorded_slabs) != scene->slab_count)
        return 0;

    /* Keep the same input guard and output delta as the checked snapshot implementation. */
    for (unsigned offset = 0; offset < 0xc0; offset += 4) {
        if ((offset >= 4 && offset <= 0x20) || (offset >= 0x44 && offset <= 0x54) ||
            (written_options & (UINT64_C(1) << (offset/4))))
            continue;
        uint32_t input = read_word(scene->input_options + offset);
        if (input == read_word(scene->output_options + offset) && input != read_word(scene->options + offset))
            return 0;
    }

    uint32_t head = read_word(workspace + 0x20);
    int result = WorldReplayApply(slabs, scene->slab_count, steps, step_count, reference_order, &head);
    if (!result)
        return 0;
    memcpy(visits, scene->output_visits, scene->visit_bytes);
    *scene->nearest = scene->output_nearest;
    for (unsigned offset = 0; offset < 0xc0; offset += 4) {
        uint32_t output = read_word(scene->output_options + offset);
        if (output != read_word(scene->input_options + offset) ||
            (written_options & (UINT64_C(1) << (offset/4))))
            memcpy(scene->options + offset, &output, sizeof(output));
    }
    memcpy(workspace + 0x20, &head, sizeof(head));
    return result;
}

static int publish_locked(volatile LONG64 *state, uint64_t stamp, const ReplayScene *scene,
    const ReplayStep *steps, unsigned step_count, const int32_t *reference_order, uint64_t written_options)
{
    if (!CollisionTryCommit(state, stamp))
        return 0;
    int result = 0;
    __try {
        result = publish_scene(scene, steps, step_count, reference_order, written_options);
    } __finally {
        if (!CollisionEndCommit(state, stamp))
            abort();
    }
    return result;
}

__declspec(dllexport) int WorldReplayPublish(volatile LONG64 *state, uint64_t stamp, const ReplayScene *scene,
    const ReplayStep *steps, unsigned step_count, const int32_t *reference_order)
{
    return publish_locked(state, stamp, scene, steps, step_count, reference_order, 0);
}

typedef struct {
    ReplayScene scene;
    ReplayInput input;
    uint64_t stamp;
    DWORD thread;
    unsigned step_count;
    int ready;
    unsigned char workspace[0x70], input_options[0xc0], output_options[0xc0];
    uint32_t slab_addresses[MAX_SLABS];
    int32_t *order;
    ReplayStep *steps;
    unsigned char *visits;
} CapturedReplay;

static int matches_input(const ReplayInput *captured, const ReplayInput *current)
{
    return current && current->workspace == captured->workspace && current->graph == captured->graph &&
        current->map == captured->map && current->start == captured->start &&
        current->goal == captured->goal && current->mode == captured->mode;
}

static int scan_order(const ReplaySlab *slabs, unsigned slab_count, uint32_t address,
                      int32_t *input_order, const int32_t *positions, unsigned prefix, ReplayStep *steps)
{
    unsigned sorted[MAX_SLABS];
    if (!sort_slabs(slabs, slab_count, sorted))
        return 0;
    int slab = -1;
    unsigned count = slab_count * RECORDS_PER_SLAB;
    for (unsigned i = 0; i < count; ++i) {
        if (slab < 0 || address - slabs[slab].address >= SLAB_RECORD_BYTES)
            slab = find_slab(slabs, sorted, slab_count, address);
        if (slab < 0)
            return 0;
        uint32_t offset = address - slabs[slab].address;
        if (offset >= SLAB_RECORD_BYTES || offset % RECORD_SIZE)
            return 0;

        int32_t index = slab * RECORDS_PER_SLAB + (int32_t)(offset / RECORD_SIZE);
        const unsigned char *record = slabs[slab].records + offset;
        if (input_order) {
            input_order[i] = index;
        } else {
            uint32_t position = (uint32_t)positions[index];
            steps[i].input_position = position;
            if (position < prefix) {
                steps[i].input_position |= COPY_PAYLOAD;
                memcpy(steps[i].payload, record, LINK_OFFSET);
                memcpy(steps[i].payload + LINK_OFFSET, record + 16, sizeof(uint32_t));
            }
        }
        address = read_word(record + LINK_OFFSET);
    }
    return address == 0;
}

static CapturedReplay *capture_start(const ReplayScene *scene, const ReplayInput *input,
                                    uint64_t stamp, unsigned *allocated, int prepared)
{
    if (!(prepared ? has_prepared_world_options(scene->options) : has_recordable_options(scene->options)))
        return NULL;
    uint32_t visit_bytes = read_word(scene->workspace + 8);
    if (!visit_bytes || visit_bytes > (prepared ? (1u << 16) : (1u << 20)) || !read_word(scene->workspace + 0x10))
        return NULL;
    ReplaySlab slabs[MAX_SLABS];
    unsigned slab_count = bind_slabs(scene->workspace, slabs, prepared ? 32u : MAX_SLABS, NULL);
    if (!slab_count)
        return NULL;
    unsigned count = slab_count * RECORDS_PER_SLAB;
    unsigned bytes = (unsigned)sizeof(CapturedReplay) + count * (unsigned)(sizeof(int32_t) + sizeof(ReplayStep)) + visit_bytes;
    CapturedReplay *capture = malloc(bytes);
    if (!capture)
        return NULL;

    capture->order = (int32_t *)(capture + 1);
    capture->steps = (ReplayStep *)(capture->order + count);
    capture->visits = (unsigned char *)(capture->steps + count);
    if (!scan_order(slabs, slab_count, read_word(scene->workspace + 0x20), capture->order, NULL, 0, NULL)) {
        free(capture);
        return NULL;
    }
    capture->scene = *scene;
    capture->input = *input;
    capture->scene.recorded_slabs = capture->slab_addresses;
    capture->scene.slab_count = slab_count;
    capture->scene.recorded_workspace = capture->workspace;
    capture->scene.input_options = capture->input_options;
    capture->scene.output_options = capture->output_options;
    capture->scene.output_visits = capture->visits;
    capture->scene.visit_bytes = visit_bytes;
    capture->stamp = stamp;
    capture->thread = GetCurrentThreadId();
    capture->step_count = count;
    capture->ready = 0;
    memcpy(capture->workspace, scene->workspace, sizeof(capture->workspace));
    memcpy(capture->input_options, scene->options, sizeof(capture->input_options));
    for (unsigned i = 0; i < slab_count; ++i)
        capture->slab_addresses[i] = slabs[i].address;
    *allocated = bytes;
    return capture;
}

static int capture_finish(CapturedReplay *capture, unsigned prefix)
{
    const ReplayScene *scene = &capture->scene;
    if (!prefix || prefix > capture->step_count || !owns_scene(scene) || !same_workspace(scene) ||
        read_word(scene->options + 0x24) != 0)
        return 0;
    ReplaySlab slabs[MAX_SLABS];
    if (bind_slabs(scene->workspace, slabs, scene->slab_count, scene->recorded_slabs) != scene->slab_count)
        return 0;
    int32_t *positions = malloc(capture->step_count * sizeof(*positions));
    if (!positions)
        return 0;
    for (unsigned i = 0; i < capture->step_count; ++i)
        positions[capture->order[i]] = (int32_t)i;
    int valid = scan_order(slabs, scene->slab_count, read_word(scene->workspace + 0x20), NULL, positions, prefix, capture->steps);
    free(positions);
    if (!valid)
        return 0;

    memcpy(capture->output_options, scene->options, sizeof(capture->output_options));
    memcpy(capture->visits, (const void *)(uintptr_t)read_word(scene->workspace + 0x10), scene->visit_bytes);
    capture->scene.output_nearest = *scene->nearest;
    capture->scene.options = NULL;
    capture->scene.nearest = NULL;
    capture->ready = 1;
    return 1;
}

static CapturedReplay *begin_record_input(volatile LONG64 *state, uint64_t stamp,
    const ReplayScene *scene, const ReplayInput *input, unsigned *allocated, unsigned *foreign_owner)
{
    if (!input || input->mode != 3 || input->workspace != scene->workspace ||
        input->graph != scene->graph || input->map != scene->map ||
        !CollisionTryCommit(state, stamp))
        return NULL;
    CapturedReplay *capture = NULL;
    __try {
        /* Scene ownership follows the current router pointer, which can change during replacement. */
        if (owns_scene(scene))
            capture = capture_start(scene, input, stamp, allocated, 0);
        else if (foreign_owner)
            ++*foreign_owner;
    } __finally {
        if (!CollisionEndCommit(state, stamp))
            abort();
    }
    return capture;
}

__declspec(dllexport) CapturedReplay *WorldReplayRecordBeginInput(volatile LONG64 *state, uint64_t stamp,
    const ReplayScene *scene, const ReplayInput *input, unsigned *allocated)
{
    return begin_record_input(state, stamp, scene, input, allocated, NULL);
}

__declspec(dllexport) int WorldReplayRecordFinish(volatile LONG64 *state, CapturedReplay *capture, unsigned prefix)
{
    if (capture->ready || capture->thread != GetCurrentThreadId() || !CollisionTryCommit(state, capture->stamp))
        return 0;
    int result = 0;
    __try {
        result = capture_finish(capture, prefix);
    } __finally {
        if (!CollisionEndCommit(state, capture->stamp))
            abort();
    }
    return result;
}

static int publish_record_input(volatile LONG64 *state, uint64_t stamp, const CapturedReplay *capture,
    const ReplayInput *input, unsigned char *options, uint32_t *nearest, uint64_t written_options)
{
    if (!capture->ready || stamp != capture->stamp || !matches_input(&capture->input, input))
        return 0;
    ReplayScene scene = capture->scene;
    scene.options = options;
    scene.nearest = nearest;
    return publish_locked(state, stamp, &scene, capture->steps, capture->step_count, capture->order, written_options);
}

__declspec(dllexport) int WorldReplayPublishRecordInput(volatile LONG64 *state, uint64_t stamp, const CapturedReplay *capture,
    const ReplayInput *input, unsigned char *options, uint32_t *nearest)
{
    return publish_record_input(state, stamp, capture, input, options, nearest, 0);
}

__declspec(dllexport) void WorldReplayFreeRecord(CapturedReplay *capture)
{
    free(capture);
}

typedef void *(__fastcall *StockWorldSearch)(void *, void *, const void *, const void *,
                                            const uint32_t *, const uint32_t *, uint32_t,
                                            unsigned char *, uint32_t *);

typedef struct {
    uint32_t head;
    unsigned length;
} ReplayFrontier;

typedef struct {
    CapturedReplay *record;
    unsigned bytes;
    uint32_t nearest;
    uint32_t mxcsr;
    unsigned short x87_control, x87_status;
} CachedWorldFailure;

enum { CACHE_RECORDS = 128, CACHE_BYTES = 32 * 1024 * 1024 };

/* These input words were watched across the mode-3 passes with flags 0x20.
   The test opt-in also requires that stock leaves them unchanged. */
static const uint64_t watched_option_words = (UINT64_C(0xff) << 1) | (UINT64_C(0x1f) << 17);
/* The checked zero-radius entry copies nine words from workspace+4c to
   options+64. The exact workspace check covers the entire source range. */
static const uint64_t copied_option_words = UINT64_C(0x1ff) << (0x64/4);

typedef struct {
    volatile LONG busy, interfered, calls;
    volatile LONG64 *gate;
    volatile LONG *startup_writers;
    const volatile LONG *loader_status;
    const uint32_t *manager_slot;
    ReplayFrontier *frontier;
    StockWorldSearch stock;
    const void *recursive_return;
    uint64_t generation, ignored_options, copied_options, differing_options;
    unsigned size, bytes, next, captures, hits;
    unsigned unavailable, fp_changes, fp_mismatches, option_mismatches, nearest_mismatches;
    unsigned unsupported, foreign_owner, unsupported_fp, stock_recursions;
    unsigned prepared_captures, prepared_hits, prepared_nested, prepared_generations;
    CachedWorldFailure entries[CACHE_RECORDS];
} WorldFailureCache;

static __declspec(thread) WorldFailureCache *thread_cache;
static __declspec(thread) const void *thread_workspace;

static void reset_failure_cache(WorldFailureCache *cache)
{
    for (unsigned i = 0; i < cache->size; ++i)
        WorldReplayFreeRecord(cache->entries[i].record);
    cache->size = cache->bytes = cache->next = 0;
}

__declspec(dllexport) WorldFailureCache *WorldFailureCacheCreate(volatile LONG64 *gate,
    const uint32_t *manager_slot, ReplayFrontier *frontier, StockWorldSearch stock, int use_watched_options)
{
    if (!gate || !manager_slot || !frontier || !stock)
        return NULL;
    WorldFailureCache *cache = calloc(1, sizeof(*cache));
    if (cache) {
        cache->gate = gate;
        cache->manager_slot = manager_slot;
        cache->frontier = frontier;
        cache->stock = stock;
        if (use_watched_options) {
            cache->ignored_options = watched_option_words;
            cache->copied_options = copied_option_words;
        }
    }
    return cache;
}

__declspec(dllexport) void WorldFailureCacheBindStartup(WorldFailureCache *cache,
    volatile LONG *startup_writers, const volatile LONG *loader_status)
{
    cache->startup_writers = startup_writers;
    cache->loader_status = loader_status;
}

__declspec(dllexport) int WorldFailureCacheSealStartup(volatile LONG *writers, const volatile LONG *loader_status)
{
    return *loader_status == 2 && ReplayStartupTrySeal(writers);
}

__declspec(dllexport) void WorldFailureCacheDestroy(WorldFailureCache *cache)
{
    if (cache) {
        reset_failure_cache(cache);
        free(cache);
    }
}

__declspec(dllexport) unsigned WorldFailureCacheCount(const WorldFailureCache *cache, unsigned field)
{
    switch (field) {
    case 0: return cache->captures;
    case 1: return cache->hits;
    case 2: return cache->size;
    case 3: return cache->unavailable;
    case 4: return cache->fp_changes;
    case 5: return cache->fp_mismatches;
    case 6: return cache->option_mismatches;
    case 7: return cache->nearest_mismatches;
    case 8: return (unsigned)InterlockedCompareExchange((volatile LONG *)&cache->calls, 0, 0);
    case 9: return cache->generation == CollisionReadStamp(cache->gate) ? cache->size : 0;
    case 10: return cache->unsupported;
    case 11: return cache->foreign_owner;
    case 12: return cache->unsupported_fp;
    case 13: return cache->stock_recursions;
    case 14: return cache->prepared_captures;
    case 15: return cache->prepared_hits;
    case 16: return cache->prepared_nested;
    case 17: return cache->prepared_generations;
    default: return 0;
    }
}

__declspec(dllexport) uint64_t WorldFailureCacheOptionDifferences(const WorldFailureCache *cache)
{
    return cache->differing_options;
}

static uint64_t differing_words(const unsigned char *a, const unsigned char *b)
{
    uint64_t mask = 0;
    for (unsigned i = 0; i < 0xc0/4; ++i) {
        if (read_word(a + 4*i) != read_word(b + 4*i))
            mask |= UINT64_C(1) << i;
    }
    return mask;
}

static void capture_fp(CachedWorldFailure *entry)
{
    unsigned short control, status;
    __asm fnstcw control
    __asm fnstsw status
    entry->x87_control = control;
    entry->x87_status = status;
    entry->mxcsr = _mm_getcsr();
}

static int same_fp(const CachedWorldFailure *a, const CachedWorldFailure *b)
{
    return a->x87_control == b->x87_control && a->x87_status == b->x87_status && a->mxcsr == b->mxcsr;
}

static void store_failure(WorldFailureCache *cache, CachedWorldFailure *entry)
{
    if (entry->bytes > CACHE_BYTES)
        return;
    if (cache->ignored_options &&
        (differing_words(entry->record->input_options, entry->record->output_options) & cache->ignored_options))
        return;
    if (cache->bytes > CACHE_BYTES - entry->bytes)
        reset_failure_cache(cache);
    unsigned slot;
    if (cache->size < CACHE_RECORDS) {
        slot = cache->size++;
    } else {
        slot = cache->next++ % CACHE_RECORDS;
        cache->bytes -= cache->entries[slot].bytes;
        WorldReplayFreeRecord(cache->entries[slot].record);
    }
    cache->entries[slot] = *entry;
    cache->bytes += entry->bytes;
    entry->record = NULL;
    ++cache->captures;
}

__declspec(dllexport) void *WorldFailureCacheSearch(WorldFailureCache *, void *, const void *, const void *,
    const uint32_t *, const uint32_t *, uint32_t, unsigned char *, uint32_t *);

#include "world-prepared-replay.h"

__declspec(dllexport) void *WorldFailureCacheSearch(WorldFailureCache *cache, void *workspace,
    const void *graph, const void *map, const uint32_t *start, const uint32_t *goal, uint32_t mode,
    unsigned char *options, uint32_t *nearest)
{
    StockWorldSearch stock = cache->stock;
    InterlockedIncrement(&cache->calls);
    if (InterlockedCompareExchange(&cache->busy, 1, 0) != 0) {
        InterlockedIncrement(&cache->interfered);
        return stock(workspace, NULL, graph, map, start, goal, mode, options, nearest);
    }
    CachedWorldFailure candidate = {0};
    void *path = NULL;
    WorldFailureCache *previous_cache = thread_cache;
    const void *previous_workspace = thread_workspace;
    thread_cache = cache;
    thread_workspace = workspace;
    __try {
        /* An early stock traversal may reenter while the DLL becomes ready. */
        if (cache->startup_writers && !WorldFailureCacheSealStartup(cache->startup_writers, cache->loader_status))
            return stock(workspace, NULL, graph, map, start, goal, mode, options, nearest);
        uint64_t stamp = CollisionReadStamp(cache->gate);
        ReplayScene scene = {0};
        scene.manager_slot = cache->manager_slot;
        scene.workspace = workspace;
        scene.graph = graph;
        scene.map = map;
        scene.options = options;
        scene.nearest = nearest;
        if (!(stamp & UINT32_MAX) && use_prepared_world(cache, start, goal, mode, &scene))
            return run_prepared_world(cache, &scene, stamp, start, goal, mode);
        if (stamp & UINT32_MAX || mode != 3 || !start || !goal || !options || !nearest ||
            !has_recordable_options(options)) {
            ++cache->unsupported;
            return stock(workspace, NULL, graph, map, start, goal, mode, options, nearest);
        }
        if (cache->generation != stamp) {
            reset_failure_cache(cache);
            cache->generation = stamp;
        }
        ReplayInput input = {workspace, graph, map, *start, *goal, mode};
        candidate.nearest = *nearest;
        capture_fp(&candidate);
        if ((candidate.x87_control & 0x3f) != 0x3f || (candidate.mxcsr & 0x1f80) != 0x1f80) {
            ++cache->unsupported_fp;
            return stock(workspace, NULL, graph, map, start, goal, mode, options, nearest);
        }
        for (unsigned i = 0; i < cache->size; ++i) {
            const CachedWorldFailure *entry = &cache->entries[i];
            if (!matches_input(&entry->record->input, &input))
                continue;
            const int same_nearest = entry->nearest == candidate.nearest;
            const int same_arithmetic = same_fp(entry, &candidate);
            const uint64_t options_difference = differing_words(entry->record->input_options, options);
            const int same_options = (options_difference & ~(cache->ignored_options | cache->copied_options)) == 0;
            cache->differing_options |= options_difference;
            cache->nearest_mismatches += !same_nearest;
            cache->fp_mismatches += !same_arithmetic;
            cache->option_mismatches += !same_options;
            if (same_nearest && same_arithmetic && same_options &&
                publish_record_input(cache->gate, stamp, entry->record, &input, options, nearest, cache->copied_options)) {
                ++cache->hits;
                return NULL;
            }
        }
        LONG interference = InterlockedCompareExchange(&cache->interfered, 0, 0);
        unsigned foreign_owner = cache->foreign_owner;
        candidate.record = begin_record_input(cache->gate, stamp, &scene, &input, &candidate.bytes, &cache->foreign_owner);
        if (!candidate.record) {
            if (foreign_owner == cache->foreign_owner)
                ++cache->unavailable;
            return stock(workspace, NULL, graph, map, start, goal, mode, options, nearest);
        }
        cache->frontier->head = read_word(candidate.record->workspace + 0x20);
        cache->frontier->length = 0;
        path = stock(workspace, NULL, graph, map, start, goal, mode, options, nearest);
        CachedWorldFailure result;
        capture_fp(&result);
        const int same_arithmetic = same_fp(&candidate, &result);
        if (!path && !same_arithmetic)
            ++cache->fp_changes;
        if (!path && same_arithmetic &&
            InterlockedCompareExchange(&cache->interfered, 0, 0) == interference &&
            WorldReplayRecordFinish(cache->gate, candidate.record, cache->frontier->length))
            store_failure(cache, &candidate);
        return path;
    } __finally {
        WorldReplayFreeRecord(candidate.record);
        cache->frontier->head = 0;
        thread_cache = previous_cache;
        thread_workspace = previous_workspace;
        InterlockedExchange(&cache->busy, 0);
    }
}

static WorldFailureCache *entry_cache;

static void *__fastcall WorldFailureEntry(void *workspace, void *unused, const void *graph,
    const void *map, const uint32_t *start, const uint32_t *goal, uint32_t mode,
    unsigned char *options, uint32_t *nearest)
{
    (void)unused;
    WorldFailureCache *cache = entry_cache;
    if (thread_cache == cache && thread_workspace == workspace && _ReturnAddress() == cache->recursive_return) {
        /* The stock probe belongs to this traversal and contributes to its frontier. */
        note_prepared_nested();
        ++cache->stock_recursions;
        return cache->stock(workspace, NULL, graph, map, start, goal, mode, options, nearest);
    }
    if (owns_prepared_entry(cache, _ReturnAddress()))
        return enter_prepared_world(cache, workspace, graph, map, start, goal, mode, options, nearest);
    return WorldFailureCacheSearch(cache,workspace,graph,map,start,goal,mode,options,nearest);
}

__declspec(dllexport) StockWorldSearch WorldFailureCacheBindEntry(WorldFailureCache *cache,
                                                                const void *recursive_return)
{
    if (cache)
        cache->recursive_return = recursive_return;
    entry_cache = cache;
    return WorldFailureEntry;
}

void CollisionConfigureExecutableWriters(volatile LONG64 *state, const unsigned char *code, uintptr_t *slots);

__declspec(dllexport) void ConfigureExecutableWorldReplay(unsigned char *loader, const unsigned char *code,
    const uint32_t *manager_slot, const void *recursive_return)
{
    volatile LONG64 *gate = (volatile LONG64 *)(loader+ADMISSION_WORLD_GATE_OFFSET);
    volatile LONG *startup = (volatile LONG *)(loader+0x5c);
    uintptr_t *slots = (uintptr_t *)(loader+0x60);
    CollisionConfigureExecutableWriters(gate, code, slots);
    if (*(const uint32_t *)(loader+ADMISSION_WORLD_CONTROL_OFFSET))
        return;
    ReplayFrontier *frontier = (ReplayFrontier *)(loader+ADMISSION_WORLD_FRONTIER-0x12db000u);
#pragma warning(suppress: 4055)
    StockWorldSearch stock = (StockWorldSearch)(code+ADMISSION_WORLD_ENTRY-ADMISSION_WRITER_BASE+0x80);
    WorldFailureCache *cache = WorldFailureCacheCreate(gate, manager_slot, frontier, stock, 1);
    if (!cache)
        return;
    WorldFailureCacheBindStartup(cache, startup, (volatile LONG *)loader);
    StockWorldSearch *dispatch = (StockWorldSearch *)(loader+ADMISSION_WORLD_TARGET-0x12db000u);
    if (read_word(code + 0xe7c) == 1)
        bind_prepared_world(cache, (struct PreparedRelay *)(loader + ADMISSION_WORLD_PREPARED_OFFSET));
    *dispatch = WorldFailureCacheBindEntry(cache, recursive_return);
}

__declspec(dllexport) WorldFailureCache *WorldFailureExecutableCache(void)
{
    return entry_cache;
}
