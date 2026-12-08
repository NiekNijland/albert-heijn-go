# AGENTS.md

Unofficial Go client for Albert Heijn's mobile API and public website, package `albertheijn`. It is the Go member of three packages (PHP, Go, Rust) that share one behaviour; the PHP package is the behavioural reference and the shared specification binds all three.

- Run `scripts/check.sh` (`FULL=1` adds the coverage floor of 85%). It must exit 0 with zero findings.
- Lints are strict (see `.golangci.yml`, from the go-strong baseline). Do not lower the configuration; use `//nolint:name // specific reason` sparingly.
- Every API request goes through the unexported `core.send`, which owns the resilience policy: reads retry, writes make exactly one attempt and never replay. Never bypass it and never add a retry to a write.
- Phase 2 reads (products, recipes, categories, bonus promotions, stores, delivery, search) are GraphQL reads through `Client.root` or `Client.lookup`. The GraphQL documents in `documents.go`, `basket.go` and `favorites.go` are part of the contract with AH: do not reformat or trim them.
- Goldens in `golden/` are canonical JSON and are byte-diffed against the other ports. Change them only for an intended behaviour change (`AH_UPDATE_GOLDEN=1 go test -run Golden .`).
- The website reader (`Website`, `ParsePage`) is best effort because AH blocks most pages. Do not try to get around the block.
- Never print or log tokens, codes, proxy URLs or addresses. `TokenSet` and `Config` redact themselves; keep error messages free of response bodies, headers and URLs with secrets.
- Offline tests only: no default test may call the network. Live tests are behind the `live` build tag and only make anonymous reads.
- Fixtures contain anonymous, sanitised responses; never commit credentials, tokens or personal data.
- No comments beyond doc comments, no em-dashes. Do not mention other AH clients or projects in code or docs.
