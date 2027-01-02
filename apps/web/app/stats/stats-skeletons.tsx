import { Card, CardContent, CardHeader } from "@kandev/ui/card";
import { Skeleton } from "@kandev/ui/skeleton";

export function OverviewTotalsSkeleton() {
  return (
    <Card className="rounded-sm">
      <CardHeader className="pb-2">
        <Skeleton className="h-4 w-20" />
      </CardHeader>
      <CardContent className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5">
        {[...Array(5)].map((_, index) => (
          <div key={index} className="space-y-2">
            <Skeleton className="h-3 w-20" />
            <Skeleton className="h-6 w-24" />
          </div>
        ))}
      </CardContent>
    </Card>
  );
}

export function CompletedTasksSkeleton() {
  return (
    <Card className="rounded-sm">
      <CardHeader className="pb-2">
        <Skeleton className="h-4 w-36" />
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex gap-2">
          {[...Array(3)].map((_, index) => (
            <Skeleton key={index} className="h-8 w-14" />
          ))}
        </div>
        <Skeleton className="h-48 w-full" />
      </CardContent>
    </Card>
  );
}

export function ActivitySkeleton() {
  return (
    <Card className="rounded-sm">
      <CardHeader className="pb-2">
        <Skeleton className="h-4 w-36" />
      </CardHeader>
      <CardContent className="space-y-3">
        {[...Array(7)].map((_, index) => (
          <div key={index} className="flex gap-2">
            <Skeleton className="h-4 w-8" />
            {[...Array(8)].map((__, day) => (
              <Skeleton key={day} className="h-5 w-5 rounded-sm" />
            ))}
          </div>
        ))}
      </CardContent>
    </Card>
  );
}

export function RepositoryTableSkeleton() {
  return (
    <Card className="rounded-sm">
      <CardHeader className="pb-2">
        <Skeleton className="h-4 w-32" />
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="grid grid-cols-4 gap-3 border-b pb-2">
          {[...Array(4)].map((_, index) => (
            <Skeleton key={index} className="h-4 w-20" />
          ))}
        </div>
        {[...Array(4)].map((_, index) => (
          <div key={index} className="grid grid-cols-4 gap-3 border-b pb-3 last:border-0">
            {[...Array(4)].map((__, column) => (
              <Skeleton key={column} className="h-4 w-full" />
            ))}
          </div>
        ))}
      </CardContent>
    </Card>
  );
}

export function TaskTimeSkeleton() {
  return (
    <Card className="rounded-sm">
      <CardHeader className="pb-2">
        <Skeleton className="h-4 w-32" />
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex gap-2">
          <Skeleton className="h-8 w-20" />
          <Skeleton className="h-8 w-20" />
        </div>
        {[...Array(4)].map((_, index) => (
          <div key={index} className="flex items-center gap-3">
            <Skeleton className="h-4 w-4" />
            <Skeleton className="h-4 flex-1" />
            <Skeleton className="h-4 w-16" />
          </div>
        ))}
      </CardContent>
    </Card>
  );
}
