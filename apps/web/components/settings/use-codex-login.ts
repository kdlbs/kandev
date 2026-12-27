import { useEffect, useRef, useState } from "react";
import { ApiError } from "@/lib/api/client";
import { createCodexLogin, type Login, type Method } from "@/lib/api/domains/codex-login-api";
import { openExternalLink } from "@/lib/desktop/external-links";
import { isTauriWebview } from "@/lib/desktop/folder-picker";

type Options = {
  agent: string;
  revision: string;
  onClose: () => void;
  onSuccess: () => Promise<void>;
};

const starting: Login = { state: "starting", attempt_id: "" };

function begin(
  { agent, revision, onSuccess, onClose }: Options,
  method: Method,
  update: (value: Login) => void,
) {
  const api = createCodexLogin();
  let disposed = false;
  let id = "";
  let timer: ReturnType<typeof setTimeout>;
  let opened = false;
  let failures = 0;
  let cancellation: Promise<unknown> | undefined;
  function cancel() {
    disposed = true;
    clearTimeout(timer);
    if (id) cancellation ??= api.cancel(id).catch(() => undefined);
    return cancellation;
  }
  async function receive(value: Login) {
    id = value.attempt_id;
    if (disposed) {
      void cancel();
      return;
    }
    if (value.state === "succeeded") {
      id = "";
      update({ ...starting, state: "verifying" });
      await onSuccess();
      if (!disposed) onClose();
      return;
    }
    if (!["starting", "waiting", "verifying"].includes(value.state)) id = "";
    update(value);
    if (!id) return;
    if (value.state === "waiting" && method === "browser" && value.url && !opened) {
      opened = true;
      void openExternalLink(value.url).catch(() => undefined);
    }
    timer = setTimeout(() => void poll(), 1000);
  }
  function fail(error: unknown) {
    if (disposed) return;
    void cancel();
    update({
      ...starting,
      state: error instanceof ApiError && error.status === 409 ? "busy" : "failed",
    });
  }
  async function poll() {
    try {
      const next = await api.read(id);
      failures = 0;
      await receive(next);
    } catch (error) {
      if (disposed) return;
      if (id && !(error instanceof ApiError && error.status < 500) && ++failures < 3) {
        timer = setTimeout(() => void poll(), 1000 * 2 ** failures);
      } else fail(error);
    }
  }
  queueMicrotask(() => {
    if (!disposed) void api.start(agent, revision, method).then(receive).catch(fail);
  });
  return cancel;
}

export function useCodexLogin(options: Options) {
  const { agent, revision, onSuccess, onClose } = options;
  const [attempt, setAttempt] = useState<{ method: Method }>(() => ({
    method: isTauriWebview() ? "browser" : "device",
  }));
  const [login, setLogin] = useState<Login>(starting);
  const callbacks = useRef({ onSuccess, onClose });
  const stop = useRef<ReturnType<typeof begin> | null>(null);
  useEffect(() => {
    callbacks.current = { onSuccess, onClose };
  }, [onSuccess, onClose]);
  useEffect(() => {
    setLogin(starting);
    const cancel = begin(
      {
        agent,
        revision,
        onSuccess: () => callbacks.current.onSuccess(),
        onClose: () => callbacks.current.onClose(),
      },
      attempt.method,
      setLogin,
    );
    stop.current = cancel;
    return () => {
      stop.current = null;
      void cancel();
    };
  }, [agent, revision, attempt]);
  const restart = async (method: Method) => {
    const cancel = stop.current;
    setLogin(starting);
    await cancel?.();
    if (cancel && stop.current === cancel) setAttempt({ method });
  };
  return { login, method: attempt.method, restart };
}
