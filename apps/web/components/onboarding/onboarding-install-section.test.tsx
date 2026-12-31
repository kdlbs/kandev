import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { OnboardingInstallSection } from "./onboarding-install-section";

function renderSection(initiatedInstallActive: boolean) {
  return render(
    <TooltipProvider>
      <OnboardingInstallSection
        hasInstalledAgents
        initiatedInstallActive={initiatedInstallActive}
        agents={[]}
        tools={[]}
        canManage={false}
        installJobs={{}}
        initiatedInstallJobIds={{}}
        onInstall={() => {}}
        setupChecks={{}}
        onCheckSignIn={async () => undefined}
      />
    </TooltipProvider>,
  );
}

describe("OnboardingInstallSection", () => {
  afterEach(() => {
    cleanup();
  });

  it("lets the user collapse the installer while an initiated install is active", () => {
    renderSection(true);
    const trigger = screen.getByTestId("onboarding-install-more-trigger");
    expect(trigger.getAttribute("aria-expanded")).toBe("true");

    fireEvent.click(trigger);

    expect(trigger.getAttribute("aria-expanded")).toBe("false");
  });
});
