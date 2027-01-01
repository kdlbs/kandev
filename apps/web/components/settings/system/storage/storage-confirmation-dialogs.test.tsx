import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { activateLocale } from "@/lib/i18n";
import {
  DedicatedDockerDialog,
  ExternalGoCacheDialog,
  PermanentDeleteDialog,
  QuarantinePurgeDialog,
  TemporaryArtifactsDialog,
} from "./storage-confirmation-dialogs";
import { StorageCleanupReview, type StorageReviewOption } from "./storage-cleanup-review";

afterEach(cleanup);

describe("storage confirmation dialogs", () => {
  // The confirm gate is `confirmation !== phrase`, so the phrase must reach the
  // user exactly as the comparison expects it. Translating it — or letting the
  // <Trans> tag index drift off its <strong> child — would leave a dialog the
  // user cannot satisfy, and nothing else in the suite would fail.
  it("shows the untranslated phrase and only enables the action on an exact match", () => {
    const onConfirm = vi.fn();
    render(
      <PermanentDeleteDialog entry={null} open onOpenChange={vi.fn()} onConfirm={onConfirm} />,
    );

    const description = screen.getByText(/This cannot be undone/);
    expect(description.textContent).toBe(
      "This cannot be undone. Kandev will permanently remove the selected quarantine entry. Type DELETE to continue.",
    );

    const input = screen.getByLabelText("Type DELETE to confirm");
    const action = screen.getByTestId("storage-quarantine-delete-confirm") as HTMLButtonElement;
    expect(action.disabled).toBe(true);

    fireEvent.change(input, { target: { value: "delete" } });
    expect(action.disabled).toBe(true);

    fireEvent.change(input, { target: { value: "DELETE" } });
    expect(action.disabled).toBe(false);
  });

  // Two independent counts cannot share one i18next `count`, so this sentence is
  // two plural messages joined. Both forms are asserted whole.
  it("agrees both quarantine counts with their own number", () => {
    const purge = (eligibleCount: number, protectedCount: number) =>
      render(
        <QuarantinePurgeDialog
          scope="eligible"
          eligibleCount={eligibleCount}
          protectedCount={protectedCount}
          open
          onOpenChange={vi.fn()}
          onConfirm={vi.fn()}
        />,
      );

    purge(1, 1);
    expect(screen.getByText(/This will permanently remove/).textContent).toBe(
      "This will permanently remove 1 eligible item. 1 protected item remains until its retention deadline. Type DELETE ELIGIBLE to continue.",
    );

    cleanup();
    purge(3, 2);
    expect(screen.getByText(/This will permanently remove/).textContent).toBe(
      "This will permanently remove 3 eligible items. 2 protected items remain until their retention deadlines. Type DELETE ELIGIBLE to continue.",
    );
  });

  it("confirms temporary artifact cleanup without a destructive type gate", () => {
    const onConfirm = vi.fn();
    render(<TemporaryArtifactsDialog open onOpenChange={vi.fn()} onConfirm={onConfirm} />);

    expect(screen.getByText(/Eligible registered artifacts/)).toBeTruthy();
    const action = screen.getByTestId("storage-temporary-artifacts-confirm") as HTMLButtonElement;
    expect(action.disabled).toBe(false);
    fireEvent.click(action);
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("textbox")).toBeNull();
  });
});

/**
 * The pseudo-locale oracle, at unit scale.
 *
 * `i18next/no-literal-string` runs in `mode: "jsx-only"`, so a string this file
 * hands to `<ConfirmationDialog>` through a helper or a template would be
 * invisible to lint, and a clean lint is not proof the file is done. Under
 * `pseudo` every catalog message is accented, so any word-like ASCII left in a
 * dialog is a literal that never reached the catalog — except the confirmation
 * phrase, which must stay verbatim for `confirmation !== phrase` to be
 * satisfiable. These four dialogs carry the page's destructive actions, so they
 * are the ones worth pinning.
 *
 * Accessibility copy is scanned too. A screen-reader-only string is exactly the
 * kind that survives a migration untranslated, because nothing on screen looks
 * wrong — and the input's `aria-label` is the only place the confirmation phrase
 * is announced.
 */
describe("storage confirmation dialogs under the pseudo-locale", () => {
  const ACCENTED = /[À-ɏ]/;
  const WORDLIKE = /[A-Za-z]{4,}/;
  /** Attributes that carry copy, mirroring the eslint guard's include list. */
  const COPY_ATTRIBUTES = ["aria-label", "aria-description", "title", "placeholder", "alt"];

  /** Text and accessibility copy in the open dialog that is not accented. */
  function unlocalizedText(): string[] {
    const dialog = document.querySelector("[role=alertdialog]");
    if (!dialog) throw new Error("dialog did not render");
    const leftovers = new Set<string>();
    const consider = (value: string | null | undefined) => {
      const text = (value ?? "").trim();
      if (text && WORDLIKE.test(text) && !ACCENTED.test(text)) leftovers.add(text);
    };

    const walker = document.createTreeWalker(dialog, NodeFilter.SHOW_TEXT);
    let node = walker.nextNode();
    while (node) {
      consider(node.textContent);
      node = walker.nextNode();
    }
    for (const element of [dialog, ...dialog.querySelectorAll("*")]) {
      for (const attribute of COPY_ATTRIBUTES) consider(element.getAttribute(attribute));
    }
    return [...leftovers];
  }

  beforeAll(async () => {
    await activateLocale("pseudo");
  });
  afterAll(async () => {
    await activateLocale("en");
  });

  const dialogProps = { open: true, onOpenChange: vi.fn(), onConfirm: vi.fn() };

  it.each([
    ["DEDICATED", <DedicatedDockerDialog key="d" {...dialogProps} />],
    ["ADOPT", <ExternalGoCacheDialog key="a" path="" {...dialogProps} />],
    ["DELETE", <PermanentDeleteDialog key="p" entry={null} {...dialogProps} />],
    [
      "DELETE ALL NOW",
      <QuarantinePurgeDialog
        key="q"
        scope="all"
        eligibleCount={0}
        protectedCount={0}
        {...dialogProps}
      />,
    ],
  ])("leaves only the %s phrase un-accented", (phrase, element) => {
    render(element);
    // The phrase appears twice — in the sentence and in the input's aria-label —
    // and both must be the raw token, so the deduped set is exactly one entry.
    expect(unlocalizedText()).toEqual([phrase]);
    const input = screen.getByRole("textbox");
    const label = input.getAttribute("aria-label") ?? "";
    expect(label).toContain(phrase);
    expect(label.replace(phrase, "")).toMatch(ACCENTED);
  });
});

const REVIEW_CONFIRM_TEST_ID = "storage-review-confirm";
const REVIEW_BLOCKED_TEST_ID = "storage-review-blocked-reason";
const RUN_ANYWAY_TEST_ID = "storage-review-run-anyway";
const GO_OPTION_TEST_ID = "storage-review-option-go_cache";
const WORKSPACES_OPTION_TEST_ID = "storage-review-option-workspaces";

const responsiveState = vi.hoisted(() => ({ mobile: false }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: responsiveState.mobile }),
}));

const reviewOptions: StorageReviewOption[] = [
  {
    id: "go_cache",
    label: "Go build cache",
    description: "Remove older entries first.",
    estimate: { status: "measured", bytes: 39 * 1024 ** 3 },
  },
  {
    id: "workspaces",
    label: "Task workspaces",
    description: "Move orphaned workspaces to quarantine.",
    estimate: { status: "measured", bytes: 928 * 1024 ** 2 },
  },
  {
    id: "quarantine",
    label: "Quarantine",
    description: "Permanently remove quarantine entries.",
    estimate: { status: "no_estimate" },
    unavailableReason: "Use quarantine controls with typed confirmation.",
  },
];

function renderReview(overrides: Partial<Parameters<typeof StorageCleanupReview>[0]> = {}) {
  const props: Parameters<typeof StorageCleanupReview>[0] = {
    open: true,
    onOpenChange: vi.fn(),
    options: reviewOptions,
    selected: ["go_cache"],
    onSelectionChange: vi.fn(),
    policyDirty: false,
    invalidated: false,
    pending: false,
    outcome: null,
    busy: null,
    isAdmin: true,
    onCancel: vi.fn(),
    onConfirm: vi.fn(),
    onForceConfirm: vi.fn(),
    onViewHistory: vi.fn(),
    onClose: vi.fn(),
    ...overrides,
  };
  const rendered = render(<StorageCleanupReview {...props} />);
  return { props, ...rendered };
}

describe("storage cleanup review", () => {
  afterEach(() => {
    responsiveState.mobile = false;
    cleanup();
  });

  it("blocks empty, dirty, invalidated and unauthorized confirmation without dispatch", () => {
    const { props, rerender } = renderReview({ selected: [] });
    const confirm = () => screen.getByTestId(REVIEW_CONFIRM_TEST_ID) as HTMLButtonElement;
    expect(confirm().disabled).toBe(true);
    fireEvent.click(confirm());
    expect(props.onConfirm).not.toHaveBeenCalled();

    rerender(<StorageCleanupReview {...props} selected={["go_cache"]} policyDirty />);
    expect(confirm().disabled).toBe(true);
    expect(screen.getByTestId(REVIEW_BLOCKED_TEST_ID).textContent).toContain(
      "Save or reset to review cleanup.",
    );
    fireEvent.click(confirm());
    expect(props.onConfirm).not.toHaveBeenCalled();

    rerender(
      <StorageCleanupReview {...props} selected={["go_cache"]} policyDirty={false} invalidated />,
    );
    expect(confirm().disabled).toBe(true);
    expect(screen.getByTestId(REVIEW_BLOCKED_TEST_ID).textContent).toContain(
      "Cleanup options changed.",
    );

    rerender(
      <StorageCleanupReview
        {...props}
        selected={["go_cache"]}
        policyDirty={false}
        invalidated={false}
        isAdmin={false}
      />,
    );
    expect(confirm().disabled).toBe(true);
    expect(screen.getByTestId(REVIEW_BLOCKED_TEST_ID).textContent).toContain("Only administrators");
  });
});

describe("storage cleanup review details", () => {
  it("shows estimates, unavailable reasons and permanent deletion notice", () => {
    const onSelectionChange = vi.fn();
    renderReview({ onSelectionChange });
    expect(screen.getByTestId("storage-review-title").textContent).toBe("Review cleanup");
    expect(screen.getByTestId("storage-review-estimate-go_cache").textContent).toContain(
      "Estimated 39 GB",
    );
    expect(screen.getByTestId("storage-review-estimate-workspaces").textContent).toContain(
      "Estimated 0.91 GB",
    );
    const quarantine = screen.getByTestId("storage-review-option-quarantine") as HTMLInputElement;
    expect(quarantine.disabled).toBe(true);
    expect(screen.getByTestId("storage-review-row-quarantine").textContent).toContain(
      "typed confirmation",
    );
    expect(screen.getByTestId("storage-review-permanent-notice").textContent).toContain(
      "Cache deletion is permanent",
    );
    fireEvent.click(screen.getByTestId(WORKSPACES_OPTION_TEST_ID));
    expect(onSelectionChange).toHaveBeenCalledWith(["go_cache", "workspaces"]);
    fireEvent.click(screen.getByTestId(GO_OPTION_TEST_ID));
    expect(onSelectionChange).toHaveBeenCalledWith([]);
  });

  it("shows missing measurements and offers Analyze once without blocking cleanup", () => {
    const onAnalyze = vi.fn();
    renderReview({
      options: [
        { ...reviewOptions[0], estimate: { status: "not_measured" } },
        { ...reviewOptions[1], estimate: { status: "not_measured" } },
        reviewOptions[2],
      ],
      onAnalyze,
    });

    expect(screen.getAllByTestId("storage-review-analyze-hint")).toHaveLength(1);
    expect(screen.getByTestId("storage-review-estimate-go_cache").textContent).toBe("Not measured");
    expect(screen.getByTestId("storage-review-estimate-workspaces").textContent).toBe(
      "Not measured",
    );
    expect(screen.getByTestId("storage-review-estimate-quarantine").textContent).toBe(
      "No estimate",
    );
    expect((screen.getByTestId(REVIEW_CONFIRM_TEST_ID) as HTMLButtonElement).disabled).toBe(false);

    fireEvent.click(screen.getByTestId("storage-review-analyze"));
    expect(onAnalyze).toHaveBeenCalledTimes(1);
  });

  it("disables Analyze while a cleanup is pending", () => {
    const onAnalyze = vi.fn();
    renderReview({
      pending: true,
      options: [{ ...reviewOptions[0], estimate: { status: "not_measured" } }],
      onAnalyze,
    });

    const analyze = screen.getByTestId("storage-review-analyze") as HTMLButtonElement;
    expect(analyze.disabled).toBe(true);
    fireEvent.click(analyze);
    expect(onAnalyze).not.toHaveBeenCalled();
  });
});

describe("storage cleanup review actions", () => {
  it("shows a pre-run failure message when no cleanup result exists", () => {
    renderReview({
      outcome: "failed",
      outcomeMessage: "Storage settings could not be read.",
    });

    expect(screen.getByTestId("storage-review-failure-message").textContent).toBe(
      "Storage settings could not be read.",
    );
  });

  it("renders pending and busy states with separate force authorization", () => {
    const onForceConfirm = vi.fn();
    const { props, rerender } = renderReview({ pending: true });
    expect(screen.getByTestId(REVIEW_CONFIRM_TEST_ID).textContent).toContain("Clean selected");
    expect(screen.getByRole("status").textContent).toContain("Cleaning...");
    expect((screen.getByTestId(REVIEW_CONFIRM_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_TEST_ID));
    expect(props.onConfirm).not.toHaveBeenCalled();

    const busy = {
      resources: [{ kind: "test_command" as const, label: "A test command is running" }],
      forceAvailable: true,
      resourceSelection: ["go_cache"],
    };
    rerender(
      <StorageCleanupReview
        {...props}
        pending={false}
        busy={busy}
        onForceConfirm={onForceConfirm}
      />,
    );
    expect(screen.getByTestId("storage-review-busy").textContent).toContain(
      "A test command is running",
    );
    fireEvent.click(screen.getByTestId(RUN_ANYWAY_TEST_ID));
    expect(onForceConfirm).toHaveBeenCalledTimes(1);

    rerender(<StorageCleanupReview {...props} pending={false} busy={busy} isAdmin={false} />);
    expect(screen.queryByTestId(RUN_ANYWAY_TEST_ID)).toBeNull();

    rerender(<StorageCleanupReview {...props} pending={false} busy={busy} invalidated />);
    expect(screen.queryByTestId(RUN_ANYWAY_TEST_ID)).toBeNull();
    expect(screen.getByTestId("storage-review-blocked-reason").textContent).toContain(
      "review again",
    );

    rerender(
      <StorageCleanupReview
        {...props}
        pending={false}
        busy={{ ...busy, resourceSelection: ["workspaces"] }}
      />,
    );
    expect(screen.queryByTestId(RUN_ANYWAY_TEST_ID)).toBeNull();
  });

  it("switches failed and partial outcomes to history and close actions", () => {
    const onViewHistory = vi.fn();
    renderReview({ outcome: "partial", onViewHistory, selected: ["go_cache"] });
    expect(screen.getByTestId("storage-review-outcome").textContent).toContain("partial");
    expect(screen.queryByTestId(REVIEW_CONFIRM_TEST_ID)).toBeNull();
    fireEvent.click(screen.getByTestId("storage-review-view-history"));
    expect(onViewHistory).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("storage-review-close")).toBeTruthy();
  });

  it("uses a bottom drawer on phones with reachable footer actions", () => {
    responsiveState.mobile = true;
    renderReview();
    expect(screen.getByTestId("storage-review-drawer")).toBeTruthy();
    expect(screen.getByTestId("storage-review-list")).toBeTruthy();
    expect(screen.getByTestId("storage-review-footer")).toBeTruthy();
    expect((screen.getByTestId(REVIEW_CONFIRM_TEST_ID) as HTMLButtonElement).disabled).toBe(false);
  });
});
