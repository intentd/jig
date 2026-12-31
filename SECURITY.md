# Security policy

## Reporting a vulnerability

Please report it privately, not in a public issue: use **Report a vulnerability** under this repository's Security tab (<https://github.com/intentd/jig/security/advisories/new>). Say what you found, how to reproduce it, and which version. We aim to acknowledge a report within a week, and to tell you when it's fixed.

## Supported versions

jig is before 1.0: fixes go to the latest release.

## Scope

In scope: the `jig` CLI, its Go packages, its release binaries and `install.sh`.

A jig file runs commands, builds images and applies manifests with your permissions, so run only the ones you trust: that a jig file can do those things is not a vulnerability. Vulnerabilities in the tools jig calls (Docker, kind, kubectl, Helm) belong upstream.

## Verifying a release

A release's `checksums.txt` is signed with cosign, keyless, by this repository's release workflow. `install.sh` checks the signature when cosign is installed; set `JIG_REQUIRE_SIGNATURE=true` to fail without it.
