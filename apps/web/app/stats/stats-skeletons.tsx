import { Skeleton } from "@kandev/ui/skeleton";
import { StatsSection, StatsTotals } from "./stats-section";

function SkeletonRows({ count }: { count: number }) {
  return (
    <div className="space-y-4">
      {[...Array(count)].map((_, index) => (
        <div key={index} className="flex items-center justify-between gap-6">
          <Skeleton className="h-4 w-2/5" />
          <Skeleton className="h-4 w-1/4 max-w-20" />
        </div>
      ))}
    </div>
  );
}

function SkeletonHeader({ control = false }: { control?: boolean }) {
  return (
    <div className="mb-3 flex items-center justify-between md:min-h-7">
      <Skeleton className="h-4 w-1/3 max-w-32" />
      {control && <Skeleton className="h-7 w-1/3 max-w-32" />}
    </div>
  );
}

export function OverviewTotalsSkeleton() {
  return (
    <StatsTotals testId="stats-overview-totals-loading" className="md:grid-cols-5">
      {[...Array(5)].map((_, index) => (
        <div key={index} className="space-y-2 md:bg-card md:px-4 md:py-3">
          <Skeleton className="h-3 w-20" />
          <Skeleton className="h-6 w-24" />
          <Skeleton className="h-3 w-16" />
        </div>
      ))}
    </StatsTotals>
  );
}

export function CompletedTasksSkeleton() {
  return (
    <StatsSection className="h-full">
      <SkeletonHeader control />
      <Skeleton className="h-48 w-full" />
    </StatsSection>
  );
}

export function ActivitySkeleton() {
  return (
    <StatsSection className="h-full">
      <SkeletonHeader />
      <Skeleton className="h-36 w-full" />
    </StatsSection>
  );
}

export function RepositoryTableSkeleton() {
  return (
    <StatsSection className="h-full">
      <SkeletonHeader />
      <SkeletonRows count={5} />
    </StatsSection>
  );
}

export function TaskTimeSkeleton() {
  return (
    <StatsSection className="h-full">
      <SkeletonHeader control />
      <SkeletonRows count={5} />
    </StatsSection>
  );
}
