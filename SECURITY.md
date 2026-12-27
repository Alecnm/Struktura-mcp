# Security Policy

## Supported versions

Security fixes are provided for the latest tagged release.

## Reporting a vulnerability

Please do not open a public issue for security problems. Use GitHub's private
vulnerability reporting on this repository (Security -> Report a vulnerability)
or contact the maintainer directly through GitHub.

Include:

- A description of the issue and its impact.
- Steps to reproduce or a minimal proof of concept.
- Affected version or commit.
- Any suggested mitigation.

Please allow time for confirmation and a fix before public disclosure.

## Scope

Relevant areas include remote HTTP bearer authentication, allowed-root
containment and symlink handling, session and index-pool lifecycle limits,
request/response leakage, path containment inside tool calls, and
denial-of-service behavior on untrusted repositories. The server does not call
AI models and does not hold model credentials.
