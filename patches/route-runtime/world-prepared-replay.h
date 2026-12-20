/* Prepared positive paths share the arena, ownership and scene gate with failure replay. */
static CapturedReplay *PreparedWorldArenaBegin(volatile LONG64 *state, uint64_t stamp,
    const ReplayScene *scene, const ReplayInput *input)
{
    if ((input->mode != 3 && input->mode != 1) || input->workspace != scene->workspace || input->graph != scene->graph ||
        input->map != scene->map || !CollisionTryCommit(state, stamp))
        return NULL;
    CapturedReplay *capture = NULL;
    __try {
        unsigned allocated;
        if (owns_scene(scene))
            capture = capture_start(scene, input, stamp, &allocated, 1);
    } __finally {
        if (!CollisionEndCommit(state, stamp))
            abort();
    }
    return capture;
}

typedef struct {
    unsigned char workspace[0x88];
    unsigned char options[0xc0];
    uint32_t x87, mxcsr, rank, evaluator;
} PreparedBoundary;

typedef struct {
    CapturedReplay *arena;
    PreparedBoundary boundary;
    uint32_t nearest_input;
    unsigned count;
    uint32_t vertices[256];
} PreparedWorldResult;

typedef void *(__fastcall *BuildPreparedWorldPath)(void *, void *, const void *);
typedef void (__fastcall *ReleasePreparedWorldPath)(void *, void *, void *);

enum PreparedApplyStatus {
    PREPARED_BLOCKED, PREPARED_STALE, PREPARED_INPUT, PREPARED_ARITHMETIC, PREPARED_RANK,
    PREPARED_WORKSPACE, PREPARED_OPTIONS, PREPARED_ARENA, PREPARED_PATH, PREPARED_HIT
};

_Static_assert(sizeof(PreparedBoundary) == 0x158, "prepared world observer ABI");

static uint64_t prepared_option_mask(uint32_t mode)
{
    /* With flags 0x1a0 the second override tree is bypassed. The first is empty. */
    const uint64_t common = (UINT64_C(1) << (0x18/4)) | (UINT64_C(7) << (0x4c/4));
    return common | (mode == 1 ? UINT64_C(1) << (0x48/4) :
        (UINT64_C(1) << (0x04/4)) | (UINT64_C(1) << (0x08/4)) | (UINT64_C(1) << (0x14/4)));
}

static int matches_prepared_workspace(const unsigned char *workspace, const PreparedBoundary *boundary)
{
    return !memcmp(workspace, boundary->workspace, 0x20) &&
        !memcmp(workspace + 0x24, boundary->workspace + 0x24, 0x88 - 0x24);
}

/* Takes ownership of the captured arena only after creating a complete, replayable result. */
static PreparedWorldResult *PreparedWorldSeal(volatile LONG64 *state, CapturedReplay *arena,
    const PreparedBoundary *boundary, uint32_t nearest_input, const uint32_t *const *path)
{
    if (!arena || !arena->ready || !path || arena->thread != GetCurrentThreadId() ||
        !CollisionTryCommit(state, arena->stamp))
        return NULL;
    PreparedWorldResult *result = NULL;
    __try {
        const uint64_t ignored = prepared_option_mask(arena->input.mode);
        if (!owns_scene(&arena->scene) || !matches_prepared_workspace(arena->scene.workspace, boundary) ||
            memcmp(boundary->options, arena->input_options, sizeof(boundary->options)) ||
            (differing_words(arena->input_options, arena->output_options) & ignored))
            __leave;
        const uintptr_t first = (uintptr_t)path[0];
        const uintptr_t end = (uintptr_t)path[1];
        if (!first || end <= first || (end - first) % sizeof(uint32_t) || end - first > 256 * sizeof(uint32_t))
            __leave;
        unsigned count = (unsigned)((end - first) / sizeof(uint32_t));
        result = malloc(sizeof(*result));
        if (result) {
            result->arena = arena;
            result->boundary = *boundary;
            result->nearest_input = nearest_input;
            result->count = count;
            memcpy(result->vertices, path[0], count * sizeof(*result->vertices));
        }
    } __finally {
        if (!CollisionEndCommit(state, arena->stamp))
            abort();
    }
    return result;
}

static void PreparedWorldFree(PreparedWorldResult *result)
{
    if (result) {
        WorldReplayFreeRecord(result->arena);
        free(result);
    }
}

/* The relay enters only after stock preparation, with no pending stock cleanup. */
static void *PreparedWorldTryApply(volatile LONG64 *state, const PreparedWorldResult *receipt,
    const PreparedBoundary *boundary, const ReplayInput *input, unsigned char *options, uint32_t *nearest,
    BuildPreparedWorldPath build, ReleasePreparedWorldPath release, int *status)
{
    *status = PREPARED_BLOCKED;
    const CapturedReplay *arena = receipt->arena;
    if (!CollisionTryCommit(state, arena->stamp)) {
        if ((CollisionReadStamp(state) >> 32) != (arena->stamp >> 32))
            *status = PREPARED_STALE;
        return NULL;
    }
    void *path = NULL, *result = NULL;
    __try {
        ReplayScene scene = arena->scene;
        scene.options = options;
        scene.nearest = nearest;
        *status = PREPARED_INPUT;
        if (arena->thread != GetCurrentThreadId() || !matches_input(&arena->input, input) || !owns_scene(&scene) ||
            receipt->nearest_input != *nearest)
            __leave;
        *status = PREPARED_ARITHMETIC;
        if (boundary->x87 != receipt->boundary.x87 || boundary->mxcsr != receipt->boundary.mxcsr)
            __leave;
        *status = PREPARED_RANK;
        if (boundary->rank != receipt->boundary.rank || boundary->evaluator != receipt->boundary.evaluator)
            __leave;
        *status = PREPARED_WORKSPACE;
        if (!matches_prepared_workspace(scene.workspace, &receipt->boundary))
            __leave;
        *status = PREPARED_OPTIONS;
        if (differing_words(receipt->boundary.options, scene.options) & ~prepared_option_mask(input->mode))
            __leave;
        *status = PREPARED_ARENA;
        ReplaySlab slabs[MAX_SLABS];
        if (bind_slabs(scene.workspace, slabs, scene.slab_count, scene.recorded_slabs) != scene.slab_count)
            __leave;

        struct PathLink { uint32_t unused[2], vertex; struct PathLink *previous; } nodes[256];
        for (unsigned i = 0; i < receipt->count; ++i) {
            nodes[i].vertex = receipt->vertices[i];
            nodes[i].previous = i ? &nodes[i-1] : NULL;
        }
        path = build(scene.workspace, NULL, &nodes[receipt->count-1]);
        if (!path) {
            *status = PREPARED_PATH;
            __leave;
        }
        uint32_t head = read_word(scene.workspace + 0x20);
        if (!WorldReplayApply(slabs, scene.slab_count, arena->steps, arena->step_count, arena->order, &head))
            __leave;
        memcpy((void *)(uintptr_t)read_word(scene.workspace + 0x10), scene.output_visits, scene.visit_bytes);
        *nearest = scene.output_nearest;
        for (unsigned offset = 0; offset < sizeof(receipt->boundary.options); offset += 4) {
            uint32_t output = read_word(scene.output_options + offset);
            if (output != read_word(scene.input_options + offset))
                memcpy(options + offset, &output, sizeof(output));
        }
        memcpy(scene.workspace + 0x20, &head, sizeof(head));
        result = path;
        path = NULL;
        *status = PREPARED_HIT;
    } __finally {
        __try {
            if (path)
                release(arena->scene.workspace, NULL, path);
        } __finally {
            if (!CollisionEndCommit(state, arena->stamp))
                abort();
        }
    }
    return result;
}
typedef struct {
    WorldFailureCache *cache;
    struct PreparedRelay *relay;
    const void *caller;
    BuildPreparedWorldPath build;
    ReleasePreparedWorldPath release;
    PreparedWorldResult *entries[2];
    ReplayInput previous;
    uint64_t generation;
    unsigned used;
    int primed;
} PreparedDispatcher;

typedef struct {
    ReplayScene scene;
    ReplayInput input;
    uint64_t stamp;
    int nested;
    unsigned traversals;
    LONG interference;
    CapturedReplay *arena;
    PreparedBoundary boundary;
    uint32_t nearest;
} PreparedScope;

static PreparedDispatcher prepared_dispatcher;
static __declspec(thread) PreparedScope *prepared_scope;

struct PreparedRelay {
    volatile LONG thread;
    const void *workspace;
    void *(__cdecl *dispatch)(const PreparedBoundary *, const unsigned char *, unsigned);
};

_Static_assert(offsetof(struct PreparedRelay, dispatch) == 8, "prepared world relay ABI");

static void discard_prepared_results(PreparedDispatcher *dispatch)
{
    for (unsigned i = 0; i < dispatch->used; ++i)
        PreparedWorldFree(dispatch->entries[i]);
    dispatch->used = 0;
    dispatch->primed = 0;
}

static void *run_prepared_world(WorldFailureCache *cache, const ReplayScene *scene, uint64_t stamp,
    const uint32_t *start, const uint32_t *goal, uint32_t mode)
{
    PreparedDispatcher *dispatch = &prepared_dispatcher;
    if (dispatch->generation != stamp) {
        discard_prepared_results(dispatch);
        dispatch->generation = stamp;
        ++cache->prepared_generations;
    }
    PreparedScope scope = {0};
    scope.scene = *scene;
    scope.input = (ReplayInput){scene->workspace, scene->graph, scene->map, *start, *goal, mode};
    scope.stamp = stamp;
    scope.interference = InterlockedCompareExchange(&cache->interfered, 0, 0);
    scope.nearest = *scene->nearest;
    prepared_scope = &scope;
    dispatch->relay->workspace = scene->workspace;
    InterlockedExchange(&dispatch->relay->thread, (LONG)GetCurrentThreadId());
    void *path = NULL;
    __try {
        path = cache->stock(scene->workspace, NULL, scene->graph, scene->map, start, goal, mode,
            scene->options, scene->nearest);
        if (scope.nested) {
            ++cache->prepared_nested;
            __leave;
        }
        if (scope.arena && path && scope.interference == InterlockedCompareExchange(&cache->interfered, 0, 0)) {
            CachedWorldFailure result;
            capture_fp(&result);
            const uint32_t x87 = result.x87_control | ((uint32_t)result.x87_status << 16);
            if (scope.boundary.x87 == x87 && scope.boundary.mxcsr == result.mxcsr &&
                WorldReplayRecordFinish(cache->gate, scope.arena, cache->frontier->length)) {
                PreparedWorldResult *receipt = PreparedWorldSeal(cache->gate, scope.arena, &scope.boundary,
                    scope.nearest, path);
                if (receipt) {
                    scope.arena = NULL;
                    if (dispatch->used == 2) {
                        PreparedWorldFree(dispatch->entries[0]);
                        dispatch->entries[0] = dispatch->entries[1];
                        --dispatch->used;
                    }
                    dispatch->entries[dispatch->used++] = receipt;
                    ++cache->prepared_captures;
                }
            }
        }
        dispatch->previous = scope.input;
        dispatch->primed = 1;
    } __finally {
        InterlockedExchange(&dispatch->relay->thread, 0);
        cache->frontier->head = 0;
        prepared_scope = NULL;
        WorldReplayFreeRecord(scope.arena);
    }
    return path;
}

static void *__cdecl prepared_core_dispatch(const PreparedBoundary *boundary, const unsigned char *frame, unsigned x87_tags)
{
    PreparedDispatcher *dispatch = &prepared_dispatcher;
    PreparedScope *scope = prepared_scope;
    if (!scope || scope->nested || ++scope->traversals != 1 ||
        read_word(frame + 0x38) || read_word(frame + 0x3c) || read_word(frame + 0x40) ||
        !has_prepared_world_options(boundary->options) ||
        x87_tags || (boundary->x87 & 0x3f) != 0x3f ||
        (boundary->mxcsr & 0x1f80) != 0x1f80)
        return NULL;
    if (boundary->evaluator != (scope->input.mode == 1 ? 0x674e40u : 0x674250u))
        return NULL;

    for (unsigned i = dispatch->used; i > 0; --i) {
        int status;
        void *path = PreparedWorldTryApply(dispatch->cache->gate, dispatch->entries[i-1], boundary, &scope->input,
            scope->scene.options, scope->scene.nearest, dispatch->build, dispatch->release, &status);
        if (path) {
            ++dispatch->cache->prepared_hits;
            return path;
        }
        if (status == PREPARED_STALE || status == PREPARED_BLOCKED)
            return NULL;
    }
    if (dispatch->primed && matches_input(&dispatch->previous, &scope->input)) {
        scope->nearest = *scope->scene.nearest;
        scope->arena = PreparedWorldArenaBegin(dispatch->cache->gate, scope->stamp, &scope->scene, &scope->input);
        if (scope->arena) {
            scope->boundary = *boundary;
            dispatch->cache->frontier->length = 0;
            dispatch->cache->frontier->head = read_word(boundary->workspace + 0x20);
        }
    }
    return NULL;
}

static void note_prepared_nested(void)
{
    if (prepared_scope)
        prepared_scope->nested = 1;
}

static __declspec(thread) WorldFailureCache *prepared_outer;

static int use_prepared_world(const WorldFailureCache *cache, const uint32_t *start,
    const uint32_t *goal, uint32_t mode, const ReplayScene *scene)
{
    return prepared_outer == cache && start && goal && scene->nearest && scene->options &&
        (mode == 3 || mode == 1) && has_prepared_world_options(scene->options) && owns_scene(scene);
}

static int owns_prepared_entry(WorldFailureCache *cache, const void *caller)
{
    return cache == prepared_dispatcher.cache && caller == prepared_dispatcher.caller;
}

static void *enter_prepared_world(WorldFailureCache *cache, void *workspace, const void *graph, const void *map,
    const uint32_t *start, const uint32_t *goal, uint32_t mode, unsigned char *options, uint32_t *nearest)
{
    WorldFailureCache *previous = prepared_outer;
    prepared_outer = cache;
    void *path = NULL;
    __try {
        path = WorldFailureCacheSearch(cache, workspace, graph, map, start, goal, mode, options, nearest);
    } __finally {
        prepared_outer = previous;
    }
    return path;
}

static void bind_prepared_world(WorldFailureCache *cache, struct PreparedRelay *relay)
{
    PreparedDispatcher *dispatch = &prepared_dispatcher;
    dispatch->cache = cache;
    dispatch->relay = relay;
    dispatch->caller = (const void *)0x65f80eu;
    dispatch->build = (BuildPreparedWorldPath)0x676130u;
    dispatch->release = (ReleasePreparedWorldPath)0x674220u;
    relay->dispatch = prepared_core_dispatch;
}
