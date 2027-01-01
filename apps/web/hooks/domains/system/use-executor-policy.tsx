import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { createContext, useContext, type ReactNode } from "react";
import {
  type ExecutorAvailability,
  fetchExecutorAvailability,
  fetchExecutorPolicy,
  saveExecutorPolicy,
} from "@/lib/api/domains/executor-policy-api";

const availabilityKey = ["executor-availability"];
const policyKey = ["executor-policy"];

const ExecutorAvailabilityContext = createContext<ExecutorAvailability | undefined>(undefined);

export function useExecutorAvailability() {
  return useContext(ExecutorAvailabilityContext);
}

export function useExecutorAvailabilityQuery(enabled = true) {
  return useQuery({
    queryKey: availabilityKey,
    enabled,
    queryFn: ({ signal }) => fetchExecutorAvailability({ init: { signal } }),
    staleTime: 10_000,
    retry: false,
  });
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
    onError: () => {
      void client.invalidateQueries({ queryKey: policyKey });
      void client.invalidateQueries({ queryKey: availabilityKey });
    },
  });
  return { policy, save };
}

export function ExecutorAvailabilityProvider({ children }: { children: ReactNode }) {
  const availability = useExecutorAvailabilityQuery().data;
  return (
    <ExecutorAvailabilityContext.Provider value={availability}>
      {children}
    </ExecutorAvailabilityContext.Provider>
  );
}
