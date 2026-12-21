// Package gitsync reads generic git sync sources (Workflow Sync and Prompt
// Sync provider "git") over the git protocol: a shallow, sparse fetch cache
// per repository URL that lists and reads a configured directory over HTTPS
// or SSH. HTTPS credentials are injected per fetch through a credential
// helper fed from the child environment; SSH fetches authenticate with the
// backend host's SSH identities in a clean git environment.
package gitsync
