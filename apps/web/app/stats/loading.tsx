import { Skeleton } from "@kandev/ui/skeleton";
import {
  ActivitySkeleton,
  CompletedTasksSkeleton,
  OverviewTotalsSkeleton,
  RepositoryTableSkeleton,
  TaskTimeSkeleton,
} from "./stats-skeletons";

export default function StatsLoading() {
  return (
    <div className="flex h-full min-h-0 w-full flex-col bg-background">
      <header className="flex items-center gap-3 p-4 pb-3 shrink-0">
        <Skeleton className="h-8 w-16" />
        <div className="flex items-center gap-2">
          <Skeleton className="h-4 w-32" />
          <Skeleton className="h-4 w-4" />
          <Skeleton className="h-4 w-48" />
        </div>
        <div className="ml-auto flex items-center gap-2">
          <Skeleton className="h-7 w-48" />
          <Skeleton className="h-7 w-24" />
        </div>
      </header>
      <div className="flex-1 overflow-auto">
        <div className="max-w-7xl mx-auto p-6">
          <div className="space-y-4">
            <OverviewTotalsSkeleton />
            <div className="grid gap-4 lg:grid-cols-3">
              <div className="lg:col-span-2">
                <CompletedTasksSkeleton />
              </div>
              <ActivitySkeleton />
            </div>
            <div className="grid gap-4 lg:grid-cols-3">
              <div className="lg:col-span-2">
                <RepositoryTableSkeleton />
              </div>
              <TaskTimeSkeleton />
            </div>
            <Skeleton className="h-44 w-full" />
          </div>
        </div>
      </div>
    </div>
  );
}
