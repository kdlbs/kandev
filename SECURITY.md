# Security

## Reporting a vulnerability

Please [report vulnerabilities privately on GitHub](https://github.com/kdlbs/kandev/security/advisories/new).
Include the affected version, steps to reproduce the issue, and its potential impact.
Keep sensitive details out of public issues and discussions.

## Release tag signing

The Kandev team holds the private key for **Kandev Release Signing**, a dedicated
project key used by the [release workflow](.github/workflows/release.yml) to sign
stable release tags.

The [OpenPGP public key](.github/release-signing-key.asc) has this fingerprint:

`FFB03BCD68F5BCBBD2D1767A84EAB9CE3B8EF52F`

If the private key is lost or compromised, we will stop using it, rotate the key,
and publish the replacement public key and fingerprint in this repository.
