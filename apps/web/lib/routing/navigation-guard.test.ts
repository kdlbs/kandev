import { afterEach, expect, it, vi } from "vitest";
import {
  clearNavigationBlockerForTests,
  pushNavigationState,
  registerPhoneOverlayHistory,
  setNavigationBlocker,
  subscribeHistoryCommit,
} from "./navigation-guard";

afterEach(clearNavigationBlockerForTests);

it("publishes exact committed locations including silent native replacements", () => {
  window.history.replaceState({}, "", "/t/task-a?sessionId=first#plan");
  const listener = vi.fn();
  const unsubscribe = subscribeHistoryCommit(listener);
  window.history.replaceState({}, "", "/t/task-a?sessionId=second#changes");
  expect(listener).toHaveBeenLastCalledWith(
    "/t/task-a?sessionId=first#plan",
    "/t/task-a?sessionId=second#changes",
  );
  pushNavigationState({}, "", "/settings");
  expect(listener).toHaveBeenLastCalledWith("/t/task-a?sessionId=second#changes", "/settings");
  unsubscribe();
  window.history.pushState({}, "", "/stats");
  expect(listener).toHaveBeenCalledTimes(2);
});

it("does not publish rejected or failed history mutations", () => {
  window.history.replaceState({}, "", "/settings");
  const listener = vi.fn();
  const unsubscribe = subscribeHistoryCommit(listener);
  const unblock = setNavigationBlocker((intent) => intent.cancel());
  pushNavigationState({}, "", "/stats");
  expect(listener).not.toHaveBeenCalled();
  expect(() => window.history.pushState({}, "", "https://other.example/settings")).toThrow();
  expect(listener).not.toHaveBeenCalled();
  unblock();
  pushNavigationState({}, "", "/stats");
  expect(listener).toHaveBeenCalledOnce();
  unsubscribe();
});

const overlayId = () => window.history.state?.__kandevPhoneOverlay ?? null;

it.each([
  ["a push", () => pushNavigationState({}, "", "/settings")],
  ["a native replace", () => window.history.replaceState({}, "", "/settings")],
])("prompts on Back after %s takes over a phone overlay entry", async (_name, navigate) => {
  window.history.replaceState({}, "", "/t/task-a");
  registerPhoneOverlayHistory("sheet", vi.fn());
  navigate();
  const blocker = vi.fn();
  setNavigationBlocker(blocker);

  window.history.back();

  await vi.waitFor(() => expect(blocker).toHaveBeenCalledOnce());
  await vi.waitFor(() => expect(window.location.pathname).toBe("/settings"));
});

it("keeps an overlay reopened before its close traversal lands", async () => {
  window.history.replaceState({}, "", "/t/task-a");
  const release = registerPhoneOverlayHistory("first", vi.fn());
  release();
  await Promise.resolve();
  const onBack = vi.fn();
  registerPhoneOverlayHistory("second", onBack);

  await vi.waitFor(() => expect(overlayId()).toBe("second"));
  expect(onBack).not.toHaveBeenCalled();
  window.history.back();
  await vi.waitFor(() => expect(onBack).toHaveBeenCalledOnce());
});

it("closes the last stacked overlay with one step and no prompt", async () => {
  window.history.replaceState({}, "", "/t/task-a");
  const closeLower = vi.fn();
  registerPhoneOverlayHistory("lower", closeLower);
  const closeUpper = vi.fn();
  const releaseUpper = registerPhoneOverlayHistory("upper", closeUpper);
  window.history.back();
  await vi.waitFor(() => expect(overlayId()).toBe("lower"));
  expect(closeUpper).toHaveBeenCalledOnce();
  releaseUpper();

  const blocker = vi.fn();
  setNavigationBlocker(blocker);
  window.history.back();
  await vi.waitFor(() => expect(closeLower).toHaveBeenCalledOnce());
  expect(overlayId()).toBeNull();
  expect(blocker).not.toHaveBeenCalled();
});
