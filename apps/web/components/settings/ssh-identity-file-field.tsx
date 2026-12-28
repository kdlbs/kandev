"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Input } from "@kandev/ui/input";
import { Combobox } from "@/components/combobox";
import { SSHFieldShell } from "@/components/settings/ssh-field-shell";
import {
  CUSTOM_SSH_PATH as CUSTOM_PATH,
  useSSHIdentityFiles,
} from "@/hooks/domains/settings/use-ssh-identity-files";

const FIELD_ID = "ssh-identity-file";
const FREE_TEXT_TEST_ID = "ssh-input-identity-file";
const SELECT_TEST_ID = "ssh-identity-file-select";

/**
 * Identity file chooser for the SSH connection form.
 *
 * The value names a file on the machine running the backend, not on the user's
 * own workstation and not on the remote host. That distinction is invisible in
 * a headless install, so the field offers what the backend can actually see and
 * keeps free-text entry for everything it cannot.
 *
 * Discovery is admin-gated and best-effort. Every failure path renders the
 * plain input this field replaces, so losing discovery costs no capability.
 */
export function SSHIdentityFileField({
  value,
  isDirty,
  onChange,
  absolutePaths = false,
}: {
  absolutePaths?: boolean;
  value: string;
  isDirty: boolean;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  const { discovery, identities, options } = useSSHIdentityFiles(absolutePaths);
  const [customMode, setCustomMode] = useState(false);

  // A saved path discovery did not return is a real configuration, not a
  // mistake: start in custom mode rather than repointing it at a key that
  // happens to be present.
  const valueIsDiscovered = identities.some(
    (identity) => (absolutePaths ? identity.path : identity.display_path) === value,
  );
  useEffect(() => {
    if (discovery.status === "ready" && value !== "" && !valueIsDiscovered) {
      setCustomMode(true);
    }
  }, [discovery.status, value, valueIsDiscovered]);

  const hint = t("executors:sshIdentityFileBackendHint");

  if (discovery.status !== "ready") {
    return (
      <SSHFieldShell
        id={FIELD_ID}
        label={t("executors:sshIdentityFilePath")}
        hint={discovery.status === "loading" ? t("executors:sshIdentityLoading") : hint}
      >
        <FreeTextPath
          absolutePaths={absolutePaths}
          value={value}
          isDirty={isDirty}
          onChange={onChange}
        />
      </SSHFieldShell>
    );
  }

  return (
    <SSHFieldShell id={FIELD_ID} label={t("executors:sshIdentityFilePath")} hint={hint}>
      <div className="space-y-1.5">
        <Combobox
          options={options}
          value={customMode ? CUSTOM_PATH : value}
          onValueChange={(next) => {
            if (next === CUSTOM_PATH) {
              setCustomMode(true);
              return;
            }
            setCustomMode(false);
            onChange(next);
          }}
          ariaLabel={t("executors:sshIdentityFilePath")}
          placeholder={t("executors:sshIdentitySelectPlaceholder")}
          searchPlaceholder={t("executors:sshIdentitySearchPlaceholder")}
          emptyMessage={t("executors:sshIdentityNoMatch")}
          testId={SELECT_TEST_ID}
        />
        {customMode && (
          <FreeTextPath
            absolutePaths={absolutePaths}
            value={value}
            isDirty={isDirty}
            onChange={onChange}
          />
        )}
      </div>
    </SSHFieldShell>
  );
}

function FreeTextPath({
  absolutePaths,
  value,
  isDirty,
  onChange,
}: {
  absolutePaths: boolean;
  value: string;
  isDirty: boolean;
  onChange: (value: string) => void;
}) {
  return (
    <Input
      id={FIELD_ID}
      data-testid={FREE_TEXT_TEST_ID}
      value={value}
      data-settings-dirty={isDirty}
      placeholder={absolutePaths ? undefined : "~/.ssh/id_ed25519"}
      onChange={(event) => onChange(event.target.value)}
    />
  );
}
