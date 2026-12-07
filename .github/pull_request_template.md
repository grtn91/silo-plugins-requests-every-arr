## What and why

<!-- What does this change, and why? Link the issue: Fixes #123 -->

## Checklist

- [ ] `gofmt -l .` is empty, `go vet ./...` and `go test -race ./...` pass
- [ ] No credentials, real API keys or local `replace` directives
- [ ] Backend response text is not passed on to Silo or logs
- [ ] Docs updated (README / docs/API_COMPATIBILITY.md) if behaviour changes
