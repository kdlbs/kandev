import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "@/lib/api/client";
import {
  fetchExecutorAvailability,
  fetchExecutorPolicy,
  saveExecutorPolicy,
} from "@/lib/api/domains/executor-policy-api";

const availabilityKey = ["executor-availability"];
const policyKey = ["executor-policy"];

export function useExecutorAvailability() {
  return useQuery({
    queryKey: availabilityKey,
    queryFn: ({ signal }) => fetchExecutorAvailability({ init: { signal } }),
    staleTime: 10_000,
    retry: false,
  }).data;
}

export function useExecutorPolicy() {
  const client = useQueryClient();
  const policy = useQuery({
    queryKey: policyKey,
    queryFn: ({ signal }) => fetchExecutorPolicy({ init: { signal } }),
    refetchInterval: (query) => (query.state.data?.status === "applying" ? 1000 : false),
    retry: false,
  });
  const save = useMutation({
    mutationFn: saveExecutorPolicy,
    onSuccess: (view) => {
      client.setQueryData(policyKey, view);
      void client.invalidateQueries({ queryKey: availabilityKey });
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 409) {
        void client.invalidateQueries({ queryKey: policyKey });
      }
    },
  });
  return { policy, save };
}
