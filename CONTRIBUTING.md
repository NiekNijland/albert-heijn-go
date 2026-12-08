# Contributing

Contributions are welcome. Before opening a pull request run `scripts/check.sh` (set `FULL=1` for the coverage gate); see [docs/testing.md](docs/testing.md).

- Include a regression test for every bug fix and update the Markdown examples when the public API changes.
- Follow the go-strong house rules enforced by `.golangci.yml`: errors are values wrapped with `%w`, `context.Context` first, no package-level mutable state, no `init()`, no panics or printing in library code, doc comments on every exported identifier, external test packages with `t.Parallel()`.
- Where a linter is wrong for one spot use `//nolint:name // specific reason`; never lower the configuration.
- Keep `go.sum` committed so CI is reproducible.
- Behaviour is shared with the PHP and Rust packages. A change to a field name, error reason, validation bound or golden file has to be made in all three.
- Never commit real names, addresses, tokens, codes or credentials. Fixtures hold anonymous, sanitised responses.
- Error messages must never contain credentials, tokens, response bodies or URLs with secrets.
- Do not add comments that restate code, and no em-dashes in text.
