"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { ApiError } from "@/lib/api/client";
import { createUser } from "@/lib/api/domains/auth-api";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsField } from "@/components/settings/settings-field";
import { SettingsOperationError } from "@/components/settings/settings-error";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: () => void;
};

type FormFields = {
  displayName: string;
  setDisplayName: (v: string) => void;
  email: string;
  setEmail: (v: string) => void;
  password: string;
  setPassword: (v: string) => void;
  role: string;
  setRole: (v: string) => void;
};

function CreateUserFields({
  displayName,
  setDisplayName,
  email,
  setEmail,
  password,
  setPassword,
  role,
  setRole,
}: FormFields) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3">
      <SettingsField
        label={t("system:createUserDisplayName")}
        labelProps={{ htmlFor: "create-user-display-name" }}
      >
        <Input
          id="create-user-display-name"
          data-testid="create-user-display-name"
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
          className={settingsControlClassName("w-full")}
        />
      </SettingsField>
      <SettingsField
        label={t("system:createUserEmail")}
        labelProps={{ htmlFor: "create-user-email" }}
      >
        <Input
          id="create-user-email"
          data-testid="create-user-email"
          type="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          className={settingsControlClassName("w-full")}
        />
      </SettingsField>
      <SettingsField
        label={t("system:createUserPassword")}
        labelProps={{ htmlFor: "create-user-password" }}
      >
        <Input
          id="create-user-password"
          data-testid="create-user-password"
          type="password"
          minLength={8}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          className={settingsControlClassName("w-full")}
        />
      </SettingsField>
      <SettingsField
        label={t("system:createUserRole")}
        labelProps={{ htmlFor: "create-user-role" }}
      >
        <Select value={role} onValueChange={setRole}>
          <SelectTrigger
            id="create-user-role"
            className={settingsControlClassName()}
            data-testid="create-user-role"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {/* `value` is the wire role sent to the API; only the child text is copy. */}
            <SelectItem value="member">{t("system:usersRoleMember")}</SelectItem>
            <SelectItem value="admin">{t("system:usersRoleAdmin")}</SelectItem>
          </SelectContent>
        </Select>
      </SettingsField>
    </div>
  );
}

export function CreateUserDialog({ open, onOpenChange, onCreated }: Props) {
  const { t } = useTranslation();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [role, setRole] = useState("member");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const reset = () => {
    setEmail("");
    setPassword("");
    setDisplayName("");
    setRole("member");
    setError(null);
  };

  const onSubmit = async () => {
    setError(null);
    setSubmitting(true);
    try {
      await createUser({ email, password, display_name: displayName, role });
      onCreated();
      onOpenChange(false);
      reset();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t("system:createUserFailed"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <SettingsDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) reset();
        onOpenChange(next);
      }}
      title={t("system:createUserTitle")}
      description={t("system:createUserDescription")}
      contentTestId="create-user-dialog"
      error={error ? <SettingsOperationError title={error} /> : undefined}
      footer={
        <>
          <Button
            variant="outline"
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => onOpenChange(false)}
          >
            {t("common:cancel")}
          </Button>
          <Button
            className={settingsActionClassName("cursor-pointer")}
            disabled={submitting}
            onClick={() => void onSubmit()}
            data-testid="create-user-submit"
          >
            {submitting ? t("system:createUserSubmitting") : t("system:createUserSubmit")}
          </Button>
        </>
      }
    >
      <CreateUserFields
        displayName={displayName}
        setDisplayName={setDisplayName}
        email={email}
        setEmail={setEmail}
        password={password}
        setPassword={setPassword}
        role={role}
        setRole={setRole}
      />
    </SettingsDialog>
  );
}
