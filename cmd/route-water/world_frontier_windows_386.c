//go:build routewaterfrontier

#include <math.h>
#include <stdint.h>
#include <string.h>

typedef struct {
    uint32_t key;
    float x;
    float z;
} frontier_wet_point;

typedef struct {
    uint32_t fixed_goal;
    frontier_wet_point *points;
    unsigned capacity;
    unsigned count;
} frontier_wet_probes;

typedef struct {
    const uint32_t *chunks;
    const uint8_t *records;
    const uint32_t *bitmap_offsets;
    const uint8_t *visited;
    uint32_t width;
    uint32_t chunk_count;
    uint32_t record_bytes;
    uint32_t bitmap_bytes;
} world_frontier;

static float frontier_float(const uint8_t *data)
{
    float value;
    memcpy(&value, data, sizeof(value));
    return value;
}

typedef struct {
    const uint8_t *data;
    uint32_t size;
    uint32_t vertices;
    uint32_t bitmap_begin;
} frontier_chunk;

static uint16_t frontier_word(const uint8_t *data)
{
    uint16_t value;
    memcpy(&value, data, sizeof(value));
    return value;
}

static int read_frontier_chunk(const world_frontier *world, uint32_t id, frontier_chunk *chunk)
{
    const uint32_t begin = world->chunks[id];
    const uint32_t end = id + 1 == world->chunk_count ? world->record_bytes : world->chunks[id + 1];
    if (begin > end || end > world->record_bytes || end - begin < 2)
        return 0;

    chunk->data = world->records + begin;
    chunk->size = end - begin;
    chunk->vertices = frontier_word(chunk->data);
    chunk->bitmap_begin = world->bitmap_offsets[id + 1];
    return 2 + 2 * chunk->vertices <= chunk->size &&
        chunk->bitmap_begin <= world->bitmap_bytes &&
        (chunk->vertices + 7) / 8 <= world->bitmap_bytes - chunk->bitmap_begin;
}

static const uint8_t *frontier_record(const frontier_chunk *chunk, uint32_t index, uint32_t size)
{
    const uint32_t begin = frontier_word(chunk->data + 2 + 2 * index);
    const uint32_t end = index + 1 == chunk->vertices ? chunk->size :
        frontier_word(chunk->data + 4 + 2 * index);
    if (begin < 2 + 2 * chunk->vertices || begin > end || end > chunk->size || size > end - begin)
        return NULL;
    return chunk->data + begin;
}

static int frontier_crossing_type(uint8_t tag)
{
    const uint8_t type = tag & 31;
    return type == 2 || type == 21;
}

static int frontier_rejects(const frontier_chunk *source_chunk, uint32_t source,
                            const frontier_chunk *target_chunk, uint32_t target)
{
    const uint8_t *from = frontier_record(source_chunk, source, 5);
    const uint8_t *to = frontier_record(target_chunk, target, 5);
    if (!from || !to)
        return 0;

    // Mode 3 rejects these links before reading weights, predecessors or geometry.
    if ((to[1] & 31) == 21)
        return 1;
    if (!(to[1] & 0x80))
        return 0;
    if (!frontier_crossing_type(from[1]) || !frontier_crossing_type(to[1]))
        return 1;

    from = frontier_record(source_chunk, source, 7);
    to = frontier_record(target_chunk, target, 7);
    return from && to && frontier_word(from + 5) != frontier_word(to + 5);
}

static int frontier_defer_wet(const world_frontier *world, const frontier_chunk *chunk,
                              uint32_t chunk_id, uint32_t vertex, uint8_t mask,
                              frontier_wet_probes *probes)
{
    if (!probes || (mask != 1 && mask != 2))
        return 0;
    const uint32_t key = (vertex << 16) | chunk_id;
    const uint8_t *record = frontier_record(chunk, vertex, 5);
    // In mode 3 a class-1 edge to the fixed goal can return a finite
    // cost before looking at terrain. The caller separately admits weights.
    if (!record || (record[1] & 31) != 2 || (mask == 1 && key == probes->fixed_goal))
        return 0;

    for (unsigned i = 0; i < probes->count; ++i) {
        if (probes->points[i].key == key)
            return 1;
    }
    if (probes->count == probes->capacity)
        return 0;
    const float x = (float)((chunk_id % world->width) * 256 + record[3]) * 0.125f;
    const float z = (float)((chunk_id / world->width) * 256 + record[4]) * 0.125f;
    probes->points[probes->count++] = (frontier_wet_point){key, x, z};
    return 1;
}

static int frontier_has_closed_exits(const world_frontier *world, uint32_t chunk_id,
                                     const frontier_chunk *chunk, uint32_t index, frontier_wet_probes *wet)
{
    const uint8_t *record = frontier_record(chunk, index, 5);
    if (!record)
        return 0;
    if (!(record[1] & 0x40))
        return 1;
    const uint32_t links = record[0];
    if (!frontier_record(chunk, index, 5 + 3 * links))
        return 0;

    for (uint32_t link = 0; link < links; ++link) {
        const uint8_t mask = record[5 + 2 * links + link];
        if (!mask)
            continue;

        const uint16_t edge = frontier_word(record + 5 + 2 * link);
        const int32_t target_id = (int32_t)chunk_id + ((int32_t)(edge >> 13) - 3) *
            (int32_t)world->width + ((edge >> 10) & 7) - 3;
        const uint32_t target_index = edge & 1023;
        if ((uint32_t)target_id >= world->chunk_count)
            return 0;
        frontier_chunk target_chunk;
        if ((uint32_t)target_id == chunk_id)
            target_chunk = *chunk;
        else if (!read_frontier_chunk(world, (uint32_t)target_id, &target_chunk))
            return 0;
        if (target_index >= target_chunk.vertices)
            return 0;

        const uint8_t bit = (uint8_t)(1u << (target_index & 7));
        if (world->visited[target_chunk.bitmap_begin + target_index / 8] & bit)
            continue;
        if (!frontier_rejects(chunk, index, &target_chunk, target_index) &&
            !frontier_defer_wet(world, &target_chunk, (uint32_t)target_id, target_index, mask, wet))
            return 0;
    }
    return 1;
}

static int open_frontier(world_frontier *world, const uint32_t *graph,
                         const uint32_t *bitmap_offsets, const uint8_t *visited,
                         uint32_t bitmap_bytes, uint32_t flags)
{
    if (!graph || !bitmap_offsets || !visited || (flags & ~0x40u) != 0x20u ||
        !bitmap_bytes || bitmap_bytes > (1u << 20))
        return 0;
    const uint32_t width = graph[0], depth = graph[1];
    if (!width || !depth || width >= 0xffffu || depth > 0xfffeu / width ||
        !graph[2] || !graph[3] || graph[4] < 2)
        return 0;
    *world = (world_frontier){
        (const uint32_t *)(uintptr_t)graph[2], (const uint8_t *)(uintptr_t)graph[3],
        bitmap_offsets, visited, width, width * depth, graph[4], bitmap_bytes
    };
    return 1;
}

static int frontier_close(const uint32_t *graph, const uint32_t *bitmap_offsets,
    const uint8_t *visited, uint32_t bitmap_bytes, uint32_t flags, uint32_t start,
    frontier_wet_probes *wet)
{
    world_frontier world;
    if (!open_frontier(&world, graph, bitmap_offsets, visited, bitmap_bytes, flags))
        return 0;
    const uint32_t start_id = start & 0xffffu, start_index = start >> 16;
    frontier_chunk start_chunk;
    if (start_id >= world.chunk_count || !read_frontier_chunk(&world, start_id, &start_chunk) ||
        start_index >= start_chunk.vertices ||
        !(visited[start_chunk.bitmap_begin + start_index / 8] & (1u << (start_index & 7))) ||
        bitmap_offsets[1] > bitmap_bytes)
        return 0;

    // In this mode synthetic endpoints cannot form a traversable boundary edge.
    // Reject a witness that nevertheless contains synthetic vertices.
    for (uint32_t i = 0; i < bitmap_offsets[1]; ++i) {
        if (visited[i])
            return 0;
    }

    for (uint32_t id = 0; id < world.chunk_count; ++id) {
        frontier_chunk chunk;
        if (!read_frontier_chunk(&world, id, &chunk))
            return 0;
        const uint32_t byte_count = (chunk.vertices + 7) / 8;
        for (uint32_t byte = 0; byte < byte_count; ++byte) {
            unsigned bits = visited[chunk.bitmap_begin + byte];
            while (bits) {
                const uint32_t index = 8 * byte + (uint32_t)__builtin_ctz(bits);
                if (index >= chunk.vertices ||
                    !frontier_has_closed_exits(&world, id, &chunk, index, wet))
                    return 0;
                bits &= bits - 1;
            }
        }
    }
    return 1;
}

// A read-only mode 3 proof. The caller holds the graph and bitmap stable
// for the call and discards the result on a routing-context change.
__declspec(dllexport) int __cdecl StandWorldFrontierClosed(
    const uint32_t *graph, const uint32_t *bitmap_offsets, const uint8_t *visited,
    uint32_t bitmap_bytes, uint32_t flags, uint32_t start)
{
    return frontier_close(graph, bitmap_offsets, visited, bitmap_bytes, flags, start, NULL);
}

static int supports_wet_weights(const uint8_t *weights)
{
    const float transition = frontier_float(weights);
    const float subgroup = frontier_float(weights + 4);
    return transition >= 0.0625f && transition <= 1e8f &&
        subgroup >= 0.0625f && subgroup <= 1e8f;
}

// Returns the number of wet targets requiring a current terrain decision, or
// -1 when this proof cannot cover the boundary. The caller owns the snapshot.
__declspec(dllexport) int __cdecl StandWorldFrontierWetTargets(
    const uint32_t *graph, const uint32_t *bitmap_offsets, const uint8_t *visited,
    uint32_t bitmap_bytes, const uint8_t *workspace, const uint8_t *options,
    uint32_t start, frontier_wet_point *points, unsigned capacity)
{
    if (!workspace || !options || !points || !capacity || capacity > 64)
        return -1;
    uint32_t flags, fixed_goal;
    memcpy(&flags, options, sizeof(flags));
    memcpy(&fixed_goal, options + 0x34, sizeof(fixed_goal));
    if (flags != 0x20 || frontier_float(options + 0xa0) != 0.0f ||
        !supports_wet_weights(workspace + 0x28) || !supports_wet_weights(workspace + 0x4c))
        return -1;

    frontier_wet_probes wet = {fixed_goal, points, capacity, 0};
    if (!frontier_close(graph, bitmap_offsets, visited, bitmap_bytes, flags, start, &wet))
        return -1;
    return (int)wet.count;
}

static const uint8_t *frontier_vertex(const world_frontier *world, uint32_t key, int *visited)
{
    const uint32_t id = key & 0xffffu, index = key >> 16;
    frontier_chunk chunk;
    if (id >= world->chunk_count || !read_frontier_chunk(world, id, &chunk) || index >= chunk.vertices)
        return NULL;
    *visited = (world->visited[chunk.bitmap_begin + index / 8] >> (index & 7)) & 1;
    return frontier_record(&chunk, index, 5);
}

typedef struct {
    int x;
    int z;
} frontier_point;

static frontier_point frontier_coordinates(const world_frontier *world, uint32_t key,
                                           const uint8_t *vertex)
{
    const int width = (int)world->width;
    const int chunk = (uint16_t)key;
    return (frontier_point){
        (chunk % width) * 256 + vertex[3],
        (chunk / width) * 256 + vertex[4]
    };
}

static int frontier_distance_exceeds(frontier_point source, frontier_point target, float threshold)
{
    if (!(threshold >= 0.0f && threshold < 100000000.0f))
        return 0;
    const int x = source.x - target.x, z = source.z - target.z;
    // These are exact eighth-metre coordinates. Allow two metres for the
    // rounding of the stock single-precision distance at the largest grid size.
    const double limit = ((double)threshold + 2.0) * 8.0;
    return (double)x * x + (double)z * z > limit * limit;
}

// Restore the observable scratch for a witnessed failure where the primary
// profile is known. Unsupported estimates leave every scratch byte untouched.
__declspec(dllexport) int __cdecl StandWorldFrontierRestore(
    const uint32_t *graph, const uint32_t *bitmap_offsets, const uint8_t *visited,
    uint32_t bitmap_bytes, const uint8_t *workspace, uint8_t *options,
    uint32_t start, uint32_t goal, float travel_factor, int apply)
{
    if (!workspace || !options)
        return 0;
    uint32_t flags;
    memcpy(&flags, options, sizeof(flags));
    world_frontier world;
    if (!open_frontier(&world, graph, bitmap_offsets, visited, bitmap_bytes, flags) ||
        frontier_float(options + 0xa0) != 0.0f)
        return 0;

    int start_visited, goal_visited;
    const uint8_t *source = frontier_vertex(&world, start, &start_visited);
    const uint8_t *target = frontier_vertex(&world, goal, &goal_visited);
    if (!source || !target || !start_visited || goal_visited)
        return 0;

    const frontier_point from = frontier_coordinates(&world, start, source);
    const frontier_point to = frontier_coordinates(&world, goal, target);
    const uint8_t *primary = workspace + 0x4c;
    if (memcmp(primary, workspace + 0x28, 9 * sizeof(float))) {
        const float threshold = frontier_float(workspace + 0x24);
        // Mode 3 with these flags returns lattice distance or the finite wet
        // rejection constant. Either selects the primary profile above the bound.
        if (!frontier_distance_exceeds(from, to, threshold))
            return 0;
    }

    float weights[9];
    memcpy(weights, primary, sizeof(weights));
    for (unsigned i = 0; i < 3; ++i) {
        const float coefficient = weights[i + 2];
        if (isnan(coefficient))
            return 0;
        if (coefficient != 0.0f)
            weights[i + 6] = 1.0f / coefficient;
    }
    if (!apply)
        return 1;
    if (flags & 0x40)
        weights[1] = travel_factor;
    memcpy(options + 0x64, weights, sizeof(weights));
    // Stock prepares a centered trial before the unrestricted search. A closed
    // boundary also excludes the restricted trial, which only removes edges.
    // The failed stock call leaves the midpoint and clears the radius.
    const float x = (float)(from.x + to.x) * 0.0625f;
    const float z = (float)(from.z + to.z) * 0.0625f;
    const float center_and_limit[5] = {x, z, x, x, 0.0f};
    memcpy(options + 0x90, center_and_limit, sizeof(center_and_limit));
    memcpy(options + 0xa4, &start, sizeof(start));
    memcpy(options + 0xb4, &goal, sizeof(goal));
    return 1;
}
