# Contributing

Thanks for your interest. This repository has a single maintainer, and only
the maintainer has write access. Outside contributions are welcome through
forks and pull requests.

## How to contribute

1. For anything larger than a small fix, open an issue first so we can agree
   on the approach before you spend time on it.
2. Fork the repository and create a branch in your fork.
3. Make your change. Before you push, run:
   ```sh
   gofmt -l .
   GOWORK=off go vet ./...
   GOWORK=off go test -race ./...
   ```
4. Open a pull request from your fork against `main`. Describe what changes
   and why, and link the issue.

## What to expect

- CI does not run on a pull request from a fork until the maintainer approves
  it. Fork runs get a read-only token and no secrets.
- Every pull request needs an approving review from the code owner, passing
  CI and resolved review threads. New pushes dismiss earlier approvals.
- Pull requests are squash-merged, so the pull request title becomes the
  commit message. Please use a [Conventional Commits](https://www.conventionalcommits.org/)
  style title, such as `fix(holyarrs): ...`.
- Changes to `.github/` (workflows, ownership, settings) from outside
  contributors are reviewed with extra care and may be declined.

## Rules for changes

- Do not commit credentials, `.env` files or real API keys, not even in tests.
  Use obvious placeholders.
- Do not add a `replace` directive that points at a local path.
- New GitHub Actions must be pinned to a full commit SHA.
- Never echo backend response bodies, headers or URLs into messages returned to
  Silo or into logs; use `internal/safeerr`.

## Security issues

Do not open a public issue for a vulnerability. Follow [SECURITY.md](SECURITY.md).

## License

By contributing, you agree that your contribution is licensed under the
AGPL-3.0, the license of this repository.
