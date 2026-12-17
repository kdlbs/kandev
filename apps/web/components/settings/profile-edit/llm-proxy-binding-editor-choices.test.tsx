import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SecretChoice } from "./llm-proxy-binding-editor-choices";

vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

afterEach(cleanup);

describe("SecretChoice", () => {
  it("shows a loading state instead of the empty list", () => {
    render(<SecretChoice secrets={[]} loading error={false} value="" onChange={() => {}} />);

    expect(screen.getByText("executors:llmProxyLoadingSecrets")).toBeTruthy();
    expect(screen.queryByText("executors:llmProxyNoSecrets")).toBeNull();
  });

  it("shows a failed load instead of the empty list", () => {
    render(<SecretChoice secrets={[]} loading={false} error value="" onChange={() => {}} />);

    expect(screen.getByText("executors:llmProxySecretsUnavailable")).toBeTruthy();
    expect(screen.queryByText("executors:llmProxyNoSecrets")).toBeNull();
  });

  it("shows the empty list after a successful read", () => {
    render(
      <SecretChoice secrets={[]} loading={false} error={false} value="" onChange={() => {}} />,
    );

    expect(screen.getByText("executors:llmProxyNoSecrets")).toBeTruthy();
  });
});
