---
title: "Manage SSH connections and executors"
description: "Set up SSH identities, trust servers, diagnose access, create executor profiles, and retire old connections."
---

# Manage SSH connections and executors

This guide helps Kandev administrators configure and maintain SSH access for remote task execution.

## Start here

Open **Settings > Executors > SSH connections**. The same link appears on the Executors page. Use the **Connections** and **Identities** tabs to move between saved records. On phone, use the Settings navigation to reach the same manager.

1. In **Identities**, choose or create the credential Kandev will use.
2. In **Connections**, save the host, port, remote account, and identity.
3. Verify the server fingerprint and run **Test SSH access**.
4. In **Executors**, create an SSH profile. Choose the connection, run **Test executor**, and save.
5. Select the profile when starting a task. See the [SSH host and workload requirements](executors.md#ssh).

An **identity** supplies authentication. A **connection** combines an identity with a server, remote account and saved host fingerprint. An **executor profile** selects a connection and configures a workload. Several profiles can share a connection. Managing SSH connections requires administrator access.

## Create and manage identities

In **Identities**, select **New identity**, enter a name, then select its source.

| Source | What to provide | When to use it |
| --- | --- | --- |
| Generate an Ed25519 key | A name | Kandev should generate and store the key. |
| Import a private key | The private key and its passphrase if required | You own an existing key and want Kandev to manage it. |
| Use a key file on this backend | The absolute path as seen by the Kandev backend | The key should stay in a file managed outside Kandev. |
| Use an SSH agent socket | The absolute path to the backend-visible socket | An external SSH agent should supply the key. The agent needs a usable identity. |

For a key file, choose a discovered backend key or enter its absolute path. Encrypted files are unavailable in the picker; import the key with its passphrase or use an SSH agent instead.

A path refers to the machine or container running the backend. A hosted backend can only use files and sockets available there. Migrated profiles that used the default agent continue to use the socket available to the backend. Managed keys use encrypted storage and are available after restart with the matching database and master key. Back up that pair together.

Select **Create identity**. In the identity detail, use **Edit** and **Save changes** to rename it. If a public key is available, use **Copy public key** or expand **Show public key**. The fingerprint identifies the key for comparison.

Select **New connection** on an identity page to start a connection with that identity selected. Test the identity by signing in through the connection.

You can also select **Create identity** while editing a connection. Enter a connection name first. Kandev saves the connection details, opens identity creation, and returns to the editor with the new identity selected. Save the edit to apply the selection. Cancelling identity creation returns to the connection without creating a key. Cancelling the returned connection edit leaves the already-created identity available in the manager.

## Create and test a direct connection

1. Select **New connection**. Enter a name, hostname or address, port, and remote account. Select the identity and leave **Use a bastion** closed.
2. Select **Save changes**. A partially configured connection can be saved and finished later. Use **Edit** to complete missing details.
3. Select **Inspect host key**. Compare the fingerprint with one obtained independently from the server operator or console. Select **Trust this host key** only after it matches the expected fingerprint.
4. In **Access**, select **Test SSH access** in the **Sign-in** row. **SSH verified** means the saved settings passed authentication. The last completed test, its time, and any failure reason remain visible after reload. A retry replaces that result; changing the connection settings requires a new test. Run a fresh test to check current reachability and login.

**Server trust** always shows the saved fingerprint. Select **Inspect host key** to compare it with the key the server currently presents. A match appears below the saved fingerprint. If it changed, verify the new fingerprint independently. A retained session may prevent replacing the saved key. In that case, create a separate connection for the replacement server and keep the old connection while the session needs it.

### Install a public key

Select **Install public key** if the account needs the selected public key. This opens a dialog on desktop and a bottom sheet on phone. Check the destination account at the top.

- **Use SSH password** uses the destination account’s existing SSH password for this attempt.
- **Use an existing identity** uses an identity that already has access to the destination.
- **Copy public key** shows the public key and manual instructions. Install it on the intended account, return to the connection and run **Test SSH access**.

For assisted installation, provide the credential and select **Review installation**. Check the account, any bastion, the trusted server fingerprint and the key being added. The final **Install public key** action writes the key and attempts authentication with it. Existing entries and restrictions remain in place.

Back or close clears the password from the form. A submitted installation can still finish after you close the surface. When the result is uncertain or installation could not verify access, check the account and run **Test SSH access** before repeating installation. **Last installation attempt** shows a previous definite failure.

### Diagnose access

In **Access > Local checks**, select **Check setup**. It checks the saved address, account, trust and credential from Kandev’s side. With a bastion, it checks both hops. A clean report means the local check found no issue. **Test SSH access** performs a live login. **Test executor** also checks for a supported remote platform.

- **Missing key or agent:** Check the file or socket on the backend. Restore access to the credential or edit the connection to select another.
- **Untrusted or changed host:** Select **Verify this server** from the check result to open the fingerprint review. Compare the fingerprint with the server operator before trusting it. A bastion has its own connection and trust decision.
- **Authentication rejected:** Confirm the remote account and selected identity. Check which public keys the account accepts.
- **Host unreachable:** Check the address, port and network from the backend. For a bastion route, resolve the first failing hop.
- **Installation refused or interrupted:** Check the remote SSH file ownership, permissions and enrollment state. Inspect the account before retrying an uncertain operation.
- **Check request failed:** Retry **Check setup** when the backend is available. Use the separate live login result for authentication evidence.

## Connect through a bastion

A bastion is a saved direct SSH connection that Kandev uses to reach another host. Each hop has its own account, identity and trusted fingerprint. Kandev supports one bastion hop.

1. Create a direct connection for the bastion. Inspect and trust its key, then test SSH access.
2. Open the destination and select **Edit**. Expand **Use a bastion** and choose the ready direct connection.
3. Save. Inspect the destination fingerprint through that route, then test the destination login.

**Create bastion** in the destination editor saves the destination draft and opens a separate connection form for the jump host. Save it and finish access setup. **Return to destination** takes you back to the original connection. Open **Edit**, choose the ready bastion and save to apply it.

If a test identifies a problem at the bastion, **Review bastion access** takes you to that hop. Repair and test the bastion, then return to the destination and retry. A failed bastion route stops at that hop.

## Configure and use an SSH executor

1. In **Settings > Executors**, create a profile of type **SSH** or open an existing SSH profile.
2. Select a **Shared connection**. The picker includes unfinished connections and explains their next step. Use **New connection** when the saved list is empty, or **Review connection** to finish a selected connection’s details and server trust.
3. Select **Test executor**. For a trusted connection that has not passed sign-in, this first tests SSH access, then checks the remote platform. Resolve any error and review separate tool or helper warnings. Saving stays unavailable until the test succeeds.
4. Set the workload options and save. Select the profile when starting a task. A first run with a disposable repository checks the shell, Git, agent command, forwarding and task workspace. See [SSH workload settings](executors.md#ssh-workload-settings).

**Manage connections** keeps the executor draft in the current Settings session. **Return to executor** resumes the original selection. **Use connection** returns and selects the ready connection you are viewing. Test the executor again before saving. If another administrator saved a newer profile while you were away, select **Discard draft and reload**, then apply your changes. Reload and sign-out clear unsaved executor context. Saved manager records remain available.

To move execution to a different server, create and test the replacement connection, update the profile, then test and save it. Retained sessions may still need the previous route. Kandev can block transport or key changes on either hop while those sessions remain recoverable. Display-name edits are still available.

### Operate a remote task

Use the task or session controls to stop and resume work. A normal **Stop** preserves the task workspace and skips cleanup scripts. **Resume** can reuse the recorded remote controller when Kandev can verify it, or start a replacement in the preserved workspace when the old controller is confirmed absent. If Kandev cannot verify ownership or reconnect, fix the underlying route and retry. **Restart session** starts a fresh process in the same session when you need to apply new launch credentials.

For a successful login followed by a launch failure, check the configured shell, remote Git access, agent command, workspace permissions, SFTP and TCP forwarding. Read the readiness result for the affected agent. An executor can use remote authentication methods and Git credentials that are configured separately from its SSH identity. See [SSH workload settings](executors.md#ssh-workload-settings).

## Remove an identity or connection

Use **Delete** on the saved item and confirm. If Delete is disabled or the server reports that the item is in use, resolve its dependencies first.

- **Connection:** Change the dependent connection’s identity or bastion selection, then save and verify the replacement route.
- **Executor:** Move the profile to a different ready connection and test it, or remove the profile if you no longer need it.
- **Session:** Open the linked session and decide whether it must stay recoverable. Keep its connection and key until the session can be retired. Reload the dependency list after that session no longer retains the route.

The dependency list uses each saved connection name, executor name, and the task title for a retained session. If the owner can no longer be resolved, the row shows that it is unavailable.

The guard also applies to identities used through a bastion. If someone adds a dependency during deletion, reload and review the current list. Deleting a saved item leaves authorized keys, referenced files and external SSH agents in place. Revoke remote authorization separately when needed.

## Handle upgrades and availability

Existing SSH executors migrate to shared connections at startup. Their profiles and task links are retained. First use can verify imported trust and the platform. Open the manager to repair incomplete routes and run **Test executor** after changing a binding. See [upgrade and recovery guidance](executors.md#upgrading-existing-ssh-executors) for backup and rollback.

If the manager is missing, confirm administrator access and check **SSH Connection Manager** in **Settings > System > Installation controls**. The control is on by default with a restart-required off switch, running/requested values and environment locks. A restart applies the change. Disabling it blocks remote SSH launch and recovery after restart; local conversion still runs and other installation controls remain independent.
