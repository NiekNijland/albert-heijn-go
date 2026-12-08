# Changelog

All notable changes to this project are documented in this file. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project follows [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-07

### Added

- Unofficial client for Albert Heijn's mobile API: products (search, details with trade item data, batch lookup in one request, lazy pagination, cross-sells, alternatives, other pack sizes, id conversion), categories, recipes, Bonus periods, sections and promotions, stores, read-only delivery availability and search suggestions.
- Account operations for a connected profile: basket (with order protection for `AddChecked` and `SetQuantityChecked`), favourite lists, receipts, member profile and active order.
- Password-less login with the one-time code of the AH app flow, rotating refresh tokens per profile, memory and file token stores and an optional `Locker` for cross-process locking.
- Bounded retries for reads, writes that are never replayed, `Error.OutcomeUnknown`, `Retry-After` parsing (seconds and HTTP dates) and an injectable clock.
- Best-effort website reader (`Website`, `ParsePage`) on `curl-impersonate`. AH blocks most pages for automated clients.
- `albertheijntest` package with a fake transport, clock and website fetcher, a harness and response factories.
- Golden files, fuzz targets for the page parser, the JSON decoder and the `Retry-After` parser, and opt-in live tests behind the `live` build tag.
