import { exerciseSSHSetupForms } from "../../helpers/ssh-setup-forms";
import { exerciseSSHVerifiedStatus } from "../../helpers/ssh-verified-status";
import { test } from "../../fixtures/test-base";
import {
  exerciseSSHLayout,
  exerciseSSHCollection,
  exerciseSSHIdentityRemoval,
} from "../../helpers/ssh-management-layout";
test("phone SSH detail and edit", async ({ backend, testPage }) => {
  const release = await backend.useEnv({ KANDEV_FEATURES_SSH_CONNECTION_MANAGER: "true" });
  try {
    await exerciseSSHLayout(testPage, backend.baseUrl, true);
  } finally {
    await testPage.close();
    await release();
  }
});

test("SSH collection distinguishes identical records and fits translations", async ({
  backend,
  testPage,
}) => {
  const release = await backend.useEnv({ KANDEV_FEATURES_SSH_CONNECTION_MANAGER: "true" });
  try {
    await exerciseSSHCollection(testPage, backend.baseUrl);
  } finally {
    await testPage.close();
    await release();
  }
});

test("SSH identity removal uses confirmation and restores useful focus", async ({
  backend,
  testPage,
}) => {
  const release = await backend.useEnv({ KANDEV_FEATURES_SSH_CONNECTION_MANAGER: "true" });
  try {
    await exerciseSSHIdentityRemoval(testPage, backend.baseUrl, true);
  } finally {
    await testPage.close();
    await release();
  }
});

test("SSH verified badges are green only for current success (UI fixtures)", async ({
  backend,
  testPage,
}) => {
  const release = await backend.useEnv({ KANDEV_FEATURES_SSH_CONNECTION_MANAGER: "true" });
  try {
    await exerciseSSHVerifiedStatus(testPage, backend.baseUrl);
  } finally {
    await testPage.close();
    await release();
  }
});

// @covers AC-EXECUTORS-SSH-SETUP-003.2, 003.3, 003.4, 003.5, 003.6
test("SSH setup forms preserve identity selection and submit backend paths", async ({
  backend,
  testPage,
}) => {
  const release = await backend.useEnv({ KANDEV_FEATURES_SSH_CONNECTION_MANAGER: "true" });
  try {
    await exerciseSSHSetupForms(testPage, backend.baseUrl, true);
  } finally {
    await testPage.close();
    await release();
  }
});
