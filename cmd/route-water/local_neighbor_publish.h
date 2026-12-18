static size_t neighbor_capacity(const void *start, const void *end, size_t width)
{
    return ((uintptr_t)end - (uintptr_t)start) / width;
}

#ifdef SIMS3UIHD_LOCAL_NEIGHBOR_ORDER
typedef int (LOCAL_CDECL *neighbor_gather_test_fn)(local_parent_record *, local_searcher *, local_frame *,
    const local_candidate_cache *);
typedef int (LOCAL_CDECL *neighbor_catch_test_fn)(neighbor_gather_test_fn, local_parent_record *, local_searcher *,
    local_frame *, const local_candidate_cache *);
static _Thread_local neighbor_catch_test_fn neighbor_catch_test;
static _Thread_local unsigned neighbor_unwind_test_phase;

LOCAL_EXPORT void LOCAL_CDECL RouteArmNeighborUnwind(unsigned phase, neighbor_catch_test_fn catcher)
{
    neighbor_unwind_test_phase = phase;
    neighbor_catch_test = catcher;
}

LOCAL_EXPORT unsigned LOCAL_CDECL RouteNeighborUnwindState(void)
{
    unsigned state = (neighbor_request_depth ? 1u : 0u) | (neighbor_admitted ? 2u : 0u) |
        (neighbor_observation ? 4u : 0u) |
        (*(const volatile uint8_t *)(uintptr_t)neighbor_observer_enabled ? 8u : 0u);
    if (TryAcquireSRWLockExclusive(&neighbor_phase)) {
        state |= 16u;
        ReleaseSRWLockExclusive(&neighbor_phase);
    }
    return state;
}

static void raise_neighbor_unwind(unsigned phase)
{
    if (neighbor_unwind_test_phase == phase) {
        neighbor_unwind_test_phase = 0;
        neighbor_catch_test = NULL;
        RaiseException(0xe0018374u + phase, 0, 0, NULL);
    }
}
#endif

static int publish_neighbor_slot(const neighbor_slot *slot, local_searcher *searcher,
    local_frame *frame, const local_candidate_cache *cache)
{
    if (!slot->ready)
        return 0;

    local_neighbor_vector *neighbors = &frame->neighbors;
    local_direction_vector *directions = &frame->geometry;
    const unsigned count = slot->count;
    if ((count && (!neighbors->begin ||
            neighbor_capacity(neighbors->begin, neighbors->capacity, sizeof(*neighbors->begin)) < count)) ||
        neighbor_capacity(frame->temporary_points.begin, frame->temporary_points.capacity,
            sizeof(local_cell)) < slot->points_capacity ||
        neighbor_capacity(directions->begin, directions->capacity,
            sizeof(*directions->begin)) < slot->directions_capacity)
        return 0;

    local_candidate *staged[neighbor_max_leaves];
    for (unsigned index = 0; index < count; ++index) {
        const neighbor_leaf key = neighbor_index->leaves[slot->first + index];
        local_candidate *candidate = find_local_candidate_key(searcher, key.position, key.identity, cache);
        if (!candidate || candidate->hash_position != key.position || candidate->hash_identity != key.identity ||
            candidate->owner.references - 1u >= UINT32_MAX - count)
            return 0;
        staged[index] = candidate;
    }

#ifdef SIMS3UIHD_LOCAL_NEIGHBOR_ORDER
    raise_neighbor_unwind(2);
#endif
    if (count) {
        uint16_t status, control;
        __asm__ volatile ("fnstsw %0; fnstcw %1" : "=m"(status), "=m"(control));
        if ((status & 0x0080u) || (control & 0x003fu) != 0x003fu)
            return 0;
        if (status & 0x0200u)
            __asm__ volatile ("fdecstp; fincstp" ::: "st");
    }
    for (unsigned index = 0; index < count; ++index) {
        ++staged[index]->owner.references;
        neighbors->begin[index] = staged[index];
    }
    if (count)
        neighbors->end = neighbors->begin + count;
    uint32_t turns = slot->turns;
    for (unsigned index = slot->directions; index; --index) {
        directions->begin[index - 1] = turns & 3u;
        turns >>= 2;
    }
    directions->end = slot->directions ? directions->begin + slot->directions : directions->begin;
    ++neighbor_hits;
    return 1;
}

static void remember_neighbor_group(const local_parent_record *parent, const local_frame *frame,
    const neighbor_capture *capture, const local_cell *points_capacity, const uint32_t *directions_capacity,
    uint16_t before_status, uint16_t after_status)
{
    neighbor_slot *slot = capture->slot;
    if (capture->invalid || frame->temporary_points.begin != frame->temporary_points.end ||
        ((before_status ^ after_status) & ~0x0200u) || (after_status & 0x0200u)) {
        slot->attempts = 3;
        return;
    }
    if (points_capacity != frame->temporary_points.capacity || directions_capacity != frame->geometry.capacity)
        return; // Retry once the ordinary gather has established the storage.
    if (capture->created) {
        const neighbor_source source = neighbor_source_for(parent);
        if (memcmp(&slot->source, &source, sizeof(source)))
            return;
        for (unsigned index = 0; index < capture->reads; ++index)
            if (*capture->addresses[index] != capture->values[index])
                return;
    }

    const size_t count = neighbor_capacity(frame->neighbors.begin, frame->neighbors.end,
        sizeof(*frame->neighbors.begin));
    const size_t directions = neighbor_capacity(frame->geometry.begin, frame->geometry.end, sizeof(uint32_t));
    const size_t points_slots = neighbor_capacity(frame->temporary_points.begin, points_capacity, sizeof(local_cell));
    const size_t direction_slots = neighbor_capacity(frame->geometry.begin, directions_capacity, sizeof(uint32_t));
    if (!count || count > neighbor_max_leaves || count > neighbor_leaf_capacity - neighbor_leaf_end ||
        directions > 16 || points_slots > UINT16_MAX || direction_slots > UINT16_MAX) {
        slot->attempts = 3;
        return;
    }

    uint32_t turns = 0;
    for (unsigned index = 0; index < directions; ++index) {
        const uint32_t direction = frame->geometry.begin[index];
        if (direction >= 4) {
            slot->attempts = 3;
            return;
        }
        turns = (turns << 2) | direction;
    }
    for (unsigned index = 0; index < count; ++index) {
        const local_candidate *candidate = frame->neighbors.begin[index];
        if (!candidate) {
            slot->attempts = 3;
            return;
        }
        neighbor_index->leaves[neighbor_leaf_end + index] =
            (neighbor_leaf){candidate->hash_position, candidate->hash_identity};
    }
    slot->first = neighbor_leaf_end;
    slot->count = (uint8_t)count;
    slot->turns = turns;
    slot->directions = (uint8_t)directions;
    slot->points_capacity = (uint16_t)points_slots;
    slot->directions_capacity = (uint16_t)direction_slots;
    slot->ready = 1;
    neighbor_leaf_end += (unsigned)count;
    ++neighbor_entries;
}

static int begin_neighbor_phase(neighbor_registration *registration)
{
    if (!TryAcquireSRWLockExclusive(&neighbor_phase))
        return 0;
    registration->held = 1;
    if (!neighbor_invalidated && neighbor_admitted)
        return 1;
    release_neighbor_phase(registration);
    return 0;
}

static __attribute__((noinline)) int gather_indexed_neighbors(local_parent_record *parent,
    local_searcher *searcher, local_frame *frame, const local_candidate_cache *cache)
{
    neighbor_registration registration = {.handler = unwind_neighbor_capture};
    register_neighbor_cleanup(&registration);
    neighbor_slot *capture_slot = NULL;
    if ((parent->cell_data || parent->kind) && frame->temporary_points.begin == frame->temporary_points.end &&
        begin_neighbor_phase(&registration)) {
        const neighbor_source source = neighbor_source_for(parent);
        neighbor_slot *slot = lookup_neighbor_slot(&source);
        if (publish_neighbor_slot(slot, searcher, frame, cache)) {
            release_neighbor_phase(&registration);
            unregister_neighbor_cleanup(&registration);
            return 1;
        }
        if (!slot->ready && slot->attempts < 3 &&
            (slot->attempts || neighbor_sources < neighbor_slot_count / 2) &&
            neighbor_normal_float(source.words[3]) && neighbor_normal_float(source.words[4])) {
            if (!slot->attempts) {
                slot->source = source;
                ++neighbor_sources;
            }
            ++slot->attempts;
            capture_slot = slot;
        }
        release_neighbor_phase(&registration);
    }

    if (capture_slot) {
        neighbor_capture capture = {.slot = capture_slot};
        const local_cell *points_capacity = frame->temporary_points.capacity;
        const uint32_t *directions_capacity = frame->geometry.capacity;
        neighbor_observation = &capture;
        *(volatile DWORD *)(uintptr_t)neighbor_observer_thread = GetCurrentThreadId();
        *(volatile uint8_t *)(uintptr_t)neighbor_observer_enabled = 1;
#ifdef SIMS3UIHD_LOCAL_NEIGHBOR_ORDER
        raise_neighbor_unwind(1);
#endif
        uint16_t before_status, after_status;
        __asm__ volatile ("fnstsw %0" : "=m"(before_status));
        gather_local_neighbors(parent, searcher, &frame->neighbors, &frame->geometry, &frame->temporary_points, cache, &capture);
        __asm__ volatile ("fnstsw %0" : "=m"(after_status));
        close_neighbor_observation();
        if (begin_neighbor_phase(&registration)) {
            remember_neighbor_group(parent, frame, &capture, points_capacity, directions_capacity,
                before_status, after_status);
            release_neighbor_phase(&registration);
        }
    } else {
        gather_local_neighbors(parent, searcher, &frame->neighbors, &frame->geometry, &frame->temporary_points, cache, NULL);
    }
    unregister_neighbor_cleanup(&registration);
    return 0;
}
