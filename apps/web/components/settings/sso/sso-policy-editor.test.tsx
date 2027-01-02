import { useState } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { SsoBinding } from "@/lib/api/domains/auth-api";
import { SsoPolicyEditor } from "./sso-policy-editor";

const BASE_BINDING: SsoBinding = {
  id: "binding-1",
  plugin_id: "plugin-1",
  provider_id: "provider-1",
  issuer: "https://idp.example",
  authorization_endpoint: "https://idp.example/auth",
  canonical_origin: "https://team.example",
  callback_url: "https://team.example/api/v1/sso/binding-1/callback",
  client_id: "client-1",
  group_claim: "groups",
  default_role: "member",
  admission_domains: ["example.com"],
  admission_groups: [],
  role_rules: [{ group: "platform-admin", role: "admin" }],
  required_groups: ["platform-admin"],
  required_groups_sha256: "coverage-digest",
  trust_unverified_email: false,
  sync_role: false,
  org_id: "org-1",
  scope_kind: "organization",
  package_digest: "package",
  revision: 3,
  enabled: true,
  suspended: false,
  config_sha256: "config",
  approved_digest: "approved",
  coverage_sha256: "coverage-digest",
  coverage_approved: true,
  status: "active",
  recovery_ready: true,
  pending_write: false,
};

const NOOP_PROPS = {
  units: [],
  busy: false,
  onSave: vi.fn(async () => ({ ok: true as const, binding: BASE_BINDING })),
  onCheckRecovery: vi.fn(async () => ({ ok: true })),
  loadLinks: vi.fn(async () => []),
  onRevokeLink: vi.fn(async () => ({ ok: true })),
  onClearGrants: vi.fn(async () => ({ ok: true })),
  onRetire: vi.fn(async () => ({ ok: true })),
  onReloadBinding: vi.fn(async () => null),
};

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function renderEditor(overrides: Partial<typeof BASE_BINDING> = {}) {
  return render(
    <SsoPolicyEditor
      {...NOOP_PROPS}
      binding={{ ...BASE_BINDING, ...overrides }}
      onReapprove={vi.fn(async () => ({ ok: true as const, binding: BASE_BINDING }))}
    />,
  );
}

describe("SsoPolicyEditor", () => {
  it("dismisses the live policy confirmation with Escape and the close button, restoring password focus", async () => {
    renderEditor();
    const password = screen.getByTestId("sso-policy-password");
    fireEvent.change(screen.getByTestId("sso-admin-groups"), {
      target: { value: "platform-admin, release-admin" },
    });
    fireEvent.change(password, { target: { value: "operator-password" } });

    const openDialog = () => {
      fireEvent.click(screen.getByTestId("sso-policy-save"));
      return screen.getByTestId("sso-policy-confirm-dialog");
    };

    const dialog = await waitFor(() => {
      const found = openDialog();
      expect(found).toBeTruthy();
      return found;
    });
    fireEvent.keyDown(dialog, { key: "Escape" });
    await waitFor(() => {
      expect(screen.queryByTestId("sso-policy-confirm-dialog")).toBeNull();
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(password);
    });

    const reopened = openDialog();
    const close = reopened.querySelector(
      '[data-settings-dialog-autofocus="true"]',
    ) as HTMLButtonElement | null;
    expect(close).not.toBeNull();
    fireEvent.click(close!);
    await waitFor(() => {
      expect(screen.queryByTestId("sso-policy-confirm-dialog")).toBeNull();
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(password);
    });
  });

  it.each([
    ["parent prop update before approval continuation", true],
    ["parent prop update alongside approval result", false],
  ])(
    "preserves unrelated dirty fields during successful coverage approval (%s)",
    async (_label, delay) => {
      const initial: SsoBinding = {
        ...BASE_BINDING,
        enabled: true,
        suspended: true,
        coverage_approved: false,
        coverage_sha256: "",
        status: "suspended",
        required_groups: ["platform-admin", "team"],
      };
      const approved: SsoBinding = {
        ...initial,
        revision: 4,
        suspended: false,
        coverage_approved: true,
        coverage_sha256: "approved-digest",
        status: "active",
      };
      const onReapprove = vi.fn(async (..._args: unknown[]) => {
        if (delay) await new Promise((resolve) => setTimeout(resolve, 0));
        return { ok: true as const, binding: approved };
      });

      function Harness() {
        const [binding, setBinding] = useState(initial);
        return (
          <SsoPolicyEditor
            {...NOOP_PROPS}
            binding={binding}
            onReapprove={async (...args) => {
              const result = await onReapprove(...args);
              setBinding(result.binding);
              return result;
            }}
          />
        );
      }

      render(<Harness />);
      const domains = screen.getByTestId("sso-admission-domains");
      fireEvent.change(domains, { target: { value: "example.com, review-draft.example.com" } });
      fireEvent.click(screen.getByTestId("sso-coverage-confirm"));
      fireEvent.change(screen.getByTestId("sso-coverage-password"), {
        target: { value: "operator-password" },
      });
      fireEvent.click(screen.getByTestId("sso-coverage-approve"));

      await waitFor(() => {
        expect(screen.getByTestId("sso-policy-status").textContent).toMatch(/Active/i);
      });
      expect(screen.queryByTestId("sso-coverage-review")).toBeNull();
      expect((domains as HTMLTextAreaElement).value).toBe("example.com, review-draft.example.com");
    },
  );
});
