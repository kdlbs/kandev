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
5. Optionally, enter a **Link ending** that is easy to type, such as `lab-boxes`. The link becomes `https://kandev.example.com/m/lab-boxes`. Leave it blank for a random ending.
6. Select **Create link**.

The dialog shows a command and a shared secret of four words, such as `maple-river-candle-fox`.

While the link is active, its command and helper downloads stay listed under **Links**. Select **Show secret** there to see the secret again. Anyone who can manage organization settings can show it. After the link closes or expires, its secret can no longer be shown.

Rules for a link ending:

- Use 3 to 32 lowercase letters, numbers, or dashes. Start and end with a letter or number.
- Two active links cannot use the same ending. You can use it again after the first link closes or expires. The new link has a new secret.
- A short or common ending is easier to guess. Someone who can reach Kandev and guesses it can send wrong secrets until Kandev briefly refuses new machines on that link, and can keep doing so. They cannot connect without the secret and your approval. If that happens, close the link and create one with a random ending.

Address rules:

- HTTPS addresses are always accepted.
- Plain HTTP is accepted only for `localhost`, loopback, and private network IP addresses (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`, and IPv6 unique-local addresses).
- Kandev rejects plain HTTP to public addresses, so the secret never crosses the internet unencrypted.

## Connect a machine

On each machine, open a terminal in the project directory and run the command from the dialog:

```bash
curl -fsS https://kandev.example.com/m/k7dm2x | sh
```

The script says which helper it downloads and shows its progress. It downloads `agentctl` for the machine's platform, checks its SHA-256 digest, and starts it. The helper then:

1. Shows the Kandev address, the local account, the project directory, and the machine's fingerprint.
2. Asks for the shared secret. Capital letters do not matter, and you can type spaces instead of dashes. It is not echoed and is never passed on the command line.
3. Asks you to confirm. Answer `n` and nothing is sent.
4. Waits for approval while the machine is pending.

If Kandev rejects the secret, the helper asks for it again without another download. Press Ctrl+C at either prompt to leave without connecting.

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

- **The command prints nothing.** The machine cannot reach the Kandev address, so the script never arrives. Open the address from that machine, and check its network, VPN, and firewall.
- **The helper download failed.** The script stops when it cannot connect within 15 seconds or the download stalls for 60 seconds. Check that the machine can reach the address in the message, then run the command again.
- **Kandev cannot read a link's secret.** The key file that protects stored secrets was lost or replaced. Close the link and create a new one. Approved machines are not affected.
- **The helper says enrollment was rejected.** The secret is wrong, or the link has expired or closed. Kandev gives the same answer in every case. Check the secret and type it again, or create a new link.
- **The helper says there were too many rejected attempts.** Kandev limits failed claims per address and per link. Wait a minute, then type the secret again.
- **The script reports an unsupported platform.** Only Linux and macOS on amd64 and arm64 are supported.
- **The helper refuses the address.** The link uses plain HTTP to a public address. Create a link with an HTTPS address.
- **The helper says the server answered with a redirect.** The helper never follows redirects, so the secret goes only to the link's address. Create a link with the address Kandev answers on directly, for example `https://` instead of `http://`.
- **The helper says another connection took over.** The same helper run connected again from somewhere else, for example a copy of the process. Stop the other copy, then run the link command again.
- **Remote machines is missing from Settings.** Confirm that you can manage organization settings and that the feature toggle is on. A restart applies the toggle.
