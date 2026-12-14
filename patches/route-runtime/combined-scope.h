#ifndef COMBINED_ROUTE_SCOPE_H
#define COMBINED_ROUTE_SCOPE_H

#include <stdint.h>
typedef int (__fastcall *Region)(void*,void*,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,
                                uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t);
typedef uint8_t (__fastcall *Search)(void*,void*,void*,void*,void*,float,void*,void*);
typedef struct {
    int32_t wide, retries, first_previous, groups, matched, capped, anomalous;
} Counters;
#define REGION_ARGS void *self, void *unused, uint32_t a1, uint32_t a2, uint32_t a3, uint32_t a4, \
    uint32_t a5, uint32_t a6, uint32_t a7, uint32_t a8, uint32_t flags, uint32_t a10, uint32_t a11, uint32_t a12
#define FORWARD_REGION self,unused,a1,a2,a3,a4,a5,a6,a7,a8,flags,a10,a11,a12

#ifndef COMBINED_SCOPE_API
#define COMBINED_SCOPE_API __declspec(dllimport)
#endif

COMBINED_SCOPE_API void ConfigureCombinedLocalRouting(Region first,Region next,Region primary,Region fallback,Search local);
COMBINED_SCOPE_API int PrimaryScopeMatches(uint32_t flags);
COMBINED_SCOPE_API int __fastcall SplitFirstRegion(REGION_ARGS);
COMBINED_SCOPE_API int __fastcall SplitNextRegion(REGION_ARGS);
COMBINED_SCOPE_API int __fastcall SplitPlannerScope(REGION_ARGS);
COMBINED_SCOPE_API int __fastcall SplitFallbackScope(REGION_ARGS);
COMBINED_SCOPE_API uint8_t __fastcall ScopedQueueRetry(void*,void*,void*,void*,void*,float,void*,void*);
COMBINED_SCOPE_API void QueueAdmissionBudget(void* searcher,uint32_t budget);
COMBINED_SCOPE_API void ResetRegionQueueStatistics(void);
COMBINED_SCOPE_API const Counters *RegionQueueStatistics(void);

#endif
