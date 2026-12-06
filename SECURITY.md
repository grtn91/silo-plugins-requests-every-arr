# Security Policy

Please do not report security vulnerabilities in a public issue.

Use GitHub's private vulnerability reporting for this repository:

https://github.com/grtn91/silo-plugins-requests-every-arr/security/advisories/new

## How the plugin handles secrets

- Each backend's API key (Seerr, Radarr, Sonarr, HolyArrs) is stored by Silo's
  connection management, passed to the plugin per call, and sent to the backend
  only as the `X-Api-Key` header.
- The plugin stores nothing on disk and keeps no state between calls.
- The plugin never logs API keys, and messages it returns to Silo are built from
  the backend's JSON error fields or a fixed description, never from raw
  response bodies, headers or URLs with credentials.
- TLS certificate validation is always on (the SDK's default HTTP client).
