#pragma once

#ifdef SIMS3UIHD_WATER_DEBUG
#include <stdint.h>

enum route_diagnostic_kind { ROUTE_EXPLICIT = 1, ROUTE_IMPLICIT, ROUTE_MANAGER };
enum route_diagnostic_phase { ROUTE_PRIMARY = 1, ROUTE_PRIMARY_FAILURE, ROUTE_FALLBACK, ROUTE_LOCAL, ROUTE_REGION, ROUTE_FILTER, ROUTE_WATER, ROUTE_LOT_TRANSITION };

typedef struct {
    uint32_t active, has_origin, has_primary, primary_flags, lot_transitions;
    uint32_t follower_low, follower_high;
    float origin[3], primary_target[2];
    int64_t lot_transition_ticks;
} route_native_metadata;

typedef struct route_diagnostic_scope {
    struct route_diagnostic_scope *parent;
    int64_t start, manager_start, manager_ticks;
    int64_t local_ticks, region_ticks, water_ticks, filter_ticks;
    uint32_t id, kind, managers, manager_depth, local, region, water, filter, primary, fallback;
    int32_t primary_failure, manager_status;
    route_native_metadata native;
} route_diagnostic_scope;

void RouteDiagnosticBegin(route_diagnostic_scope *, uint32_t kind);
void RouteDiagnosticEnd(route_diagnostic_scope *, int32_t status, void *segment_list);
void RouteDiagnosticManagerBegin(route_diagnostic_scope *);
void RouteDiagnosticManagerEnd(route_diagnostic_scope *, int32_t status);
void RouteDiagnosticPhase(uint32_t phase, int32_t status);
int64_t RouteDiagnosticTimedBegin(uint32_t phase);
int64_t RouteDiagnosticTimedEnd(uint32_t phase, int64_t start);
uint32_t RouteDiagnosticID(void);
#endif
