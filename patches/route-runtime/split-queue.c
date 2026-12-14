#include "queue-warm.c"

typedef int (__fastcall *Region)(void*,void*,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,
                                uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t);
typedef struct Scope {
    struct Scope *previous;
    int eligible;
    int inside_retry_region;
    Counters statistics;
} Scope;

static __declspec(thread) Scope *active;
static __declspec(thread) Counters completed;
static Region originalFirst, originalNext, originalPrimary, originalFallback;

EXPORT void ConfigureSplitQueue(Region first,Region next,Region primary,Region fallback)
{
    originalFirst=first;
    originalNext=next;
    originalPrimary=primary;
    originalFallback=fallback;
}

#define REGION_ARGS void *self, void *unused, uint32_t a1, uint32_t a2, uint32_t a3, uint32_t a4, \
    uint32_t a5, uint32_t a6, uint32_t a7, uint32_t a8, uint32_t flags, uint32_t a10, uint32_t a11, uint32_t a12
#define FORWARD_REGION self,unused,a1,a2,a3,a4,a5,a6,a7,a8,flags,a10,a11,a12

static int RunPlanner(Region target,int eligible,REGION_ARGS)
{
    Scope scope={active,eligible,0,quiet_route};
    int result=0;
    active=&scope;
    __try {
        result=target(FORWARD_REGION);
    }
    __finally {
        if (eligible && !scope.previous)
            completed=scope.statistics;
        active=scope.previous;
    }
    return result;
}

static int ForwardRegionWithoutQueue(Region target,REGION_ARGS)
{
    Scope *scope=active;
    if (!scope || !scope->inside_retry_region)
        return target(FORWARD_REGION);
    int result=0;
    scope->inside_retry_region=0;
    __try {
        result=target(FORWARD_REGION);
    }
    __finally {
        scope->inside_retry_region=1;
    }
    return result;
}

EXPORT int __fastcall SplitFirstRegion(REGION_ARGS)
{
    return ForwardRegionWithoutQueue(originalFirst,FORWARD_REGION);
}

static void AddQueueStatistics(Counters *total,const Counters *sample)
{
    total->wide+=sample->wide;
    total->retries+=sample->retries;
    if (total->first_previous<0)
        total->first_previous=sample->first_previous;
    total->groups+=sample->groups;
    total->matched+=sample->matched;
    total->capped+=sample->capped;
    total->anomalous+=sample->anomalous;
}

static __declspec(noinline) int RunQueueRegion(Scope *scope,REGION_ARGS)
{
    WarmFrame frame;
    const int previous=scope->inside_retry_region;
    int result=0;
    QueueWarmBegin(&frame);
    scope->inside_retry_region=1;
    __try {
        result=originalNext(FORWARD_REGION);
    }
    __finally {
        const Counters *sample=QueueWarmEnd(&frame);
        if (sample)
            AddQueueStatistics(&scope->statistics,sample);
        else
            ++scope->statistics.anomalous;
        scope->inside_retry_region=previous;
    }
    return result;
}

EXPORT int __fastcall SplitNextRegion(REGION_ARGS)
{
    Scope *scope=active;
    if (flags==RETRY_FLAG && scope && scope->eligible)
        return RunQueueRegion(scope,FORWARD_REGION);
    return ForwardRegionWithoutQueue(originalNext,FORWARD_REGION);
}

EXPORT int __fastcall SplitPlannerScope(REGION_ARGS)
{
    return RunPlanner(originalPrimary,1,FORWARD_REGION);
}

EXPORT int __fastcall SplitFallbackScope(REGION_ARGS)
{
    return RunPlanner(originalFallback,0,FORWARD_REGION);
}

EXPORT void ResetRegionQueueStatistics(void)
{
    completed=quiet_route;
}

EXPORT const Counters *RegionQueueStatistics(void)
{
    return &completed;
}

EXPORT uint8_t __fastcall ScopedQueueRetry(void *searcher, void *unused, void *context, void *sources,
                                           void *targets, float scale, void *result, void *extra)
{
    if (active && active->inside_retry_region)
        return QueueWarmRetry(searcher,unused,context,sources,targets,scale,result,extra);
    return original(searcher,unused,context,sources,targets,scale,result,extra);
}
