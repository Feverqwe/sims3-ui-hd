#define COMBINED_SCOPE_API __declspec(dllexport)
#include "combined-scope.h"

void ConfigurePrimaryScopes(Region first,Region next,Region primary,Region fallback,int allow);
void ConfigureSplitQueue(Region first,Region next,Region primary,Region fallback);
void QueueWarmBind(Search local);
int __fastcall PrimaryFirstRegion(REGION_ARGS);
int __fastcall PrimaryNextRegion(REGION_ARGS);
int __fastcall PrimaryPlannerScope(REGION_ARGS);
int __fastcall FallbackPlannerScope(REGION_ARGS);

void ConfigureCombinedLocalRouting(Region first,Region next,Region primary,Region fallback,Search local)
{
    ConfigurePrimaryScopes(first,next,primary,fallback,2);
    ConfigureSplitQueue(PrimaryFirstRegion,PrimaryNextRegion,PrimaryPlannerScope,FallbackPlannerScope);
    QueueWarmBind(local);
}
