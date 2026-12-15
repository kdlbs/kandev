---
title: "Enroll remote machines"
description: "Connect machines to Kandev with one expiring link, approve each one by fingerprint, and revoke access."
---

# Enroll remote machines

This guide shows Kandev administrators how to connect several machines with one link and decide which of them may stay connected. Each machine connects outbound to Kandev, so it needs no SSH server, no open port, and no stored credentials.

Remote machines are experimental. This release covers registration, presence, and revocation. Running tasks on an enrolled machine is not available yet.

## Before you start

- You need permission to manage organization settings.
- Turn on **Remote machines** in **Settings > System > Feature Toggles** and restart Kandev, or set `KANDEV_FEATURES_REMOTE_MACHINES=true` and restart.
- Each machine runs Linux or macOS on amd64 or arm64, and has `curl` and `sh`.
- Each machine must reach Kandev at the address you put in the link.

## Create a link

1. Open **Settings > Executors > Remote machines**. On a phone, use the Settings navigation to reach Executors.
2. Select **New link**.
3. Choose the workspace, a label such as `Lab boxes`, and how long the link stays valid (15 minutes to 7 days).
4. Check **Kandev address**. It defaults to the address the Kandev server answers on, usually the one in your browser. Change it when machines reach Kandev another way.
5. Select **Create link**.

The dialog shows a command and a shared secret. **The secret is shown only once.** Copy it before you close the dialog. If you lose it, create a new link.

While the link is active, its command and helper downloads stay listed under **Links**. They never include the secret.

Address rules:

- HTTPS addresses are always accepted.
- Plain HTTP is accepted only for `localhost`, loopback, and private network IP addresses (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`, and IPv6 unique-local addresses).
- Kandev rejects plain HTTP to public addresses, so the secret never crosses the internet unencrypted.

## Connect a machine

On each machine, open a terminal in the project directory and run the command from the dialog:

```bash
curl -fsS https://kandev.example.com/m/k7dm2x | sh
```

The script downloads the `agentctl` helper for the machine's platform, checks its SHA-256 digest, and starts it. The helper then:

1. Shows the Kandev address, the local account, the project directory, and the machine's fingerprint.
2. Asks for the shared secret. It is not echoed and is never passed on the command line.
3. Asks you to confirm. Answer `n` and nothing is sent.
4. Waits for approval while the machine is pending.

Any number of machines can use the same link at the same time, including machines with the same host name. Each helper run creates a new key in memory, so each run appears as its own machine.

The helper runs with the privileges of the account that started it. Run it from the account and directory you want Kandev to reach.

<details>
<summary>Download the helper instead of piping to sh</summary>

The link dialog and each active link list a download for each platform with its SHA-256 digest, followed by the command to run. Download the file, compare the digest, make it executable, and run:

```bash
./agentctl connect https://kandev.example.com/m/k7dm2x
```

</details>

## Approve by fingerprint

The **Machines** list shows each machine's full fingerprint, host name, platform, local account, project directory, link, and workspace.

Before you select **Approve**, compare the fingerprint with the one the machine printed. Approve only machines whose fingerprints match. Select **Deny** for any machine you do not recognize.

Approval does not depend on order. You can approve the second machine before the first.

## Machine states

| State | Meaning |
| --- | --- |
| pending | The machine claimed the link and waits for a decision. |
| online | Approved and connected. |
| disconnected | Approved, but the helper has not reported in for 45 seconds. It reconnects on its own when it can. |
| denied | An administrator denied the claim. |
| expired | The link expired or closed before anyone approved the claim. |
| revoked | An administrator revoked the machine. |
| ended | The person stopped the helper, for example with Ctrl+C. |

Closing the browser does not affect any machine.

## Revoke and clean up

- **Revoke** asks you to confirm, then disconnects an online or disconnected machine at once. The helper exits and cannot reconnect with that key. To connect the machine again, run the command from a new link.
- **Close link** stops new claims. Pending machines on that link become expired. Approved machines stay connected.
- **Dismiss** removes a denied, expired, revoked, or ended machine from the list. Its key still cannot enroll again.

## Troubleshooting

- **The helper says enrollment was rejected.** The secret is wrong, or the link has expired or closed. Kandev gives the same answer in every case. Check the secret, or create a new link.
- **The helper says there were too many rejected attempts.** Kandev limits failed claims per address and per link. Wait a minute and try again.
- **The script reports an unsupported platform.** Only Linux and macOS on amd64 and arm64 are supported.
- **The helper refuses the address.** The link uses plain HTTP to a public address. Create a link with an HTTPS address.
- **The helper says the server answered with a redirect.** The helper never follows redirects, so the secret goes only to the link's address. Create a link with the address Kandev answers on directly, for example `https://` instead of `http://`.
- **The helper says another connection took over.** The same helper run connected again from somewhere else, for example a copy of the process. Stop the other copy, then run the link command again.
- **Remote machines is missing from Settings.** Confirm that you can manage organization settings and that the feature toggle is on. A restart applies the toggle.
