# Security Policy

## Reporting a vulnerability

Please do not report security vulnerabilities in a public issue, pull request
or discussion.

Use GitHub's private vulnerability reporting for this repository:

https://github.com/grtn91/silo-plugins-requests-every-arr/security/advisories/new

You can expect an acknowledgement within 7 days. Fixes are released as a new
patch version and announced in a GitHub security advisory.

## Supported versions

Only the latest release receives security fixes.

## How the plugin handles secrets

- Each backend's API key (Seerr, Radarr, Sonarr, HolyArrs) is stored by Silo's
  connection management, passed to the plugin per call, and sent to the backend
  only as the `X-Api-Key` header.
- The plugin stores nothing on disk and keeps no state between calls.
- The plugin never logs API keys. Messages it returns to Silo are built from
  fixed descriptions and HTTP status codes, never from response bodies,
  headers or URLs, and are scrubbed for key-like text before they leave.
- Redirects to another origin are refused, so a key is never sent to a host
  other than the configured one.
- TLS certificate validation is always on.

## How the repository is protected

- Only the maintainer has write access. Everyone else contributes through a
  fork and a pull request (see [CONTRIBUTING.md](CONTRIBUTING.md)).
- `main` accepts changes only through pull requests: squash merges with a
  linear, signed history, passing CI, an approving review from a code owner
  and all review threads resolved. Force pushes and deletion are blocked.
- Release tags (`v*`) cannot be moved or deleted.
- Workflows from forks run only after the maintainer approves them, with a
  read-only token and no secrets. Workflows use only GitHub-owned actions and
  `softprops/action-gh-release`, all pinned to a full commit SHA.
- Secret scanning with push protection, Dependabot alerts and security updates
  are enabled.
