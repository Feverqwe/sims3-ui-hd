#ifndef WORLD_ARENA_REPLAY_H
#define WORLD_ARENA_REPLAY_H

#include <stdint.h>

enum {
    RECORDS_PER_SLAB = 1000,
    RECORD_SIZE = 20,
    SLAB_RECORD_BYTES = RECORDS_PER_SLAB * RECORD_SIZE,
    MAX_SLABS = 128,
    LINK_OFFSET = 12
};

#define COPY_PAYLOAD UINT32_C(0x80000000)

typedef struct {
    uint32_t address;
    unsigned char *records;
} ReplaySlab;

typedef struct {
    uint32_t input_position;
    unsigned char payload[16];
} ReplayStep;

typedef struct {
    const uint32_t *manager_slot;
    unsigned char *workspace;
    const void *graph;
    const void *map;
    unsigned char *options;
    uint32_t *nearest;
    const uint32_t *recorded_slabs;
    unsigned slab_count;
    const unsigned char *recorded_workspace;
    const unsigned char *input_options;
    const unsigned char *output_options;
    const unsigned char *output_visits;
    unsigned visit_bytes;
    uint32_t output_nearest;
} ReplayScene;

typedef struct {
    const void *workspace;
    const void *graph;
    const void *map;
    uint32_t start;
    uint32_t goal;
    uint32_t mode;
} ReplayInput;

#endif
