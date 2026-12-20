# AGENTS.md

Operating guide for agents working on **Nextcloud-MyGo**. This file holds **only** rules about how
to work in this repository. Everything describing what the product *is* or *does* belongs in
`doc/en-us/` — see [Where to read what](#where-to-read-what).

Nextcloud-MyGo is a native desktop client for Nextcloud file sync on Windows 11 (x64 and native
ARM64) and macOS 14.4+ (Apple Silicon ARM64) that reuses the Nextcloud Desktop sync engine and adds
network awareness: one account, several trusted addresses of the same server (WAN, LAN, VPN), and
safe switching between them. It is two processes shipped as one verified combination: a Go + MyGo
UI, and **SyncD**, a C++/Qt background process of the current user that links upstream `libsync`
and owns sync, credentials, endpoint choice, and recovery. They talk over an authenticated Windows
Named Pipe or macOS Unix domain socket with JSON-RPC 2.0. Treat the user's message as the change
request: plan, implement, verify, report.

## Required workflow

1. **Treat the user's message as the modification request.**
2. **Before any edit, run both pre-flight checks — every time, not only for releases:**
   - `git fetch` every remote (`origin` and `github`) and check whether the local branch is behind
     or diverged. Resolve any divergence before starting.
   - Check the upstreams per [Upstream versions](#upstream-versions). If Go, MyGo, or Nextcloud
     Desktop has a newer stable release, move to it and run its required checks first.
   - Repeat both checks right before a release commit.
3. **Read in order** per [Reading order](#reading-order). While `PLAN.md` is active, find the
   milestone and work package (`PLAN.md` §18, §19.2) the change belongs to; do not start work whose
   dependencies are not done.
4. **Keep changes scoped.** Do not revert or disturb unrelated work in the tree.
5. **Update documentation in the same change set** per
   [Documentation standards and maintenance](#documentation-standards-and-maintenance).
6. **Verify** per [Verification](#verification).
7. **Report briefly, in English and Chinese**, covering what `PLAN.md` §19.3 asks: what changed,
   the invariants (`INV-xx`) and tests it covers, upstream patches added and why, what was verified
   where (with concrete evidence), what is still unverified, any deviation from the plan, the
   current version, and the configured remotes (masked per
   [Remotes, secrets, and licensing](#remotes-secrets-and-licensing)).
8. **Ask before pushing.** The user decides when to commit, tag, and release.

## Reading order

When you need to understand code, read in this order and stop as soon as you have what you need:

1. **`doc/en-us/`** — start here, always: `architecture.md` for system shape and invariants,
   `functions/INDEX.md` to locate the right package or module, and the concept docs for behavior.
2. **`PLAN.md`** — while it is active, for anything not yet implemented: architecture, algorithms,
   the IPC contract, milestones, and acceptance.
3. **Comments in the source** — the Function Explanation Layer on each declaration.
4. **The implementation** — only when the docs and comments are insufficient, or when you must
   confirm actual behavior before changing it.

Do not jump straight to reading source bodies. Where docs and code disagree on something you are
about to change, verify against the code, then fix the docs in the same commit.

## Where to read what

| Question | Read |
|---|---|
| Active design plan, milestones, and unimplemented work (only while `PLAN.md` is active) | `PLAN.md` |
| Interface screens, wording, and design tokens (reference for the MyGo UI) | `design/` |
| Documentation map and tracked upstream versions | `doc/en-us/README.md` |
| Installation, everyday usage, folder modes, address switching, CLI/installer flags, troubleshooting | `doc/en-us/user-guide.md` |
| Two-process topology, storage boundaries, endpoint epochs, cross-cutting invariants (`INV-01`…`INV-15`) | `doc/en-us/architecture.md` |
| Package-by-package and module-by-module directory of roles and entry declarations | `doc/en-us/functions/INDEX.md` |
| The interface: threads/signals, pages, setup tour, Settings, tray, closing, updates, languages, Mock | `doc/en-us/gui.md` |
| JSON-RPC 2.0 framing, peer authentication, sessions, idempotent operations, snapshot & activity schemas | `doc/en-us/ipc.md` |
| Account creation, Login Flow v2 sessions, native OS credential stores, reauthentication, multi-account removal | `doc/en-us/accounts.md` |
| Engine adapter ownership, switching state machine, cross-origin recovery, serial scheduling, root leases | `doc/en-us/engine.md` |
| Windows Cloud Files (`CFAPI`): registration, hydration switch gate, full-file conversion, availability, removal | `doc/en-us/on-demand.md` |
| URL request surfaces, origin/redirect enforcement, and cross-origin journal resume rules | `doc/en-us/url-usage-audit.md` |
| Verified upstream contracts (Nextcloud Desktop, Nextcloud Server APIs, Qt, MyGo, Go, OS) and patch catalog | `doc/en-us/upstream.md` |
| Reused third-party code, native dependency inventory, licenses, icons, and trademark obligations | `doc/en-us/third-party.md` |
| Per-platform OS integration details (Windows x64/ARM64, macOS ARM64), verification coverage, known limitations | `doc/en-us/platform-notes.md` |
| Product verification matrix (`S01`–`S21`, `N01`–`N23`, `R01`–`R22`, `P01`–`P09`) and capability gates | `doc/en-us/acceptance.md` |
| Build prerequisites, verification commands, fast/server test tiers, and local UI dev loop | `doc/en-us/development.md` |
| Windows setup/uninstaller, macOS `.app`/`.dmg`, manifest, PE/Mach-O architecture checks, signed updates | `doc/en-us/packaging.md` |
| GitHub Actions CI, native dependency bootstrap, caches, release pipeline, and license bundle | `doc/en-us/ci.md` |
| Structural mirror rules and English→Simplified Chinese glossary | `doc/en-us/translation-guide.md` |
| Past releases and the upstream versions they used | `doc/en-us/version-history.md` |
| Shared window, form, tray, and tour controls (`MyGo-UI`) | [Working with shared Go modules](#working-with-shared-go-modules), `doc/en-us/gui.md` |

When adding a new concept doc with the code it describes, add its row here and in
`doc/*/README.md` in the same commit.

## Documentation standards and maintenance

**Docs are the primary artifact. Update them first, and never let them drift.** Put product and
architecture explanations in `doc/`, never in `AGENTS.md`.

### Audience, tone, and platform neutrality

- **Write for general users and external developers — never as progress reports to the maintainer.**
  Never write status-report banners, debug diaries, dated experiment logs, QA run transcripts, or
  phrases like `"on this test machine"` / `"by the user's decision of <date>"` in `README.md` or
  `doc/`.
- **Treat all supported platforms objectively.** Windows 11 (ARM64 and x64) and macOS 14.4+ (Apple
  Silicon ARM64) are supported targets. Never label one operating system as the "primary development
  platform" or dismiss another as an "experimental backend". State each platform's concrete OS
  mechanisms (such as Windows Cloud Files on-demand sync vs. full-file sync on macOS while File
  Provider remains future work) and actual runtime or verification limitations objectively in
  `platform-notes.md`.

### Document roles and hygiene

- **Root `README.md`**: Public landing page for users and contributors — clear product overview,
  supported platforms table, grouped core features, installation & quick start, concise CLI and
  installer flag reference, source build instructions, network & privacy transparency, and
  documentation links. Do not paste release notes, bilingual status blurbs, or troubleshooting
  diaries into `README.md`.
- **`doc/*/user-guide.md`**: Task-oriented end-user guide (installation, first-run setup, folder
  modes & availability, network addresses & switching, bulk deletion reviews & conflicts, tray/menu
  bar, CLI & installer options, troubleshooting & diagnostics). Update it whenever user-facing
  workflows or flags change.
- **Concept, architecture, and developer docs**: Authoritative, timeless specifications of
  **current** design and behavior.
  - **Integrate edits cleanly into their proper sections.** Never prepend or append raw commit
    summaries, patch changelogs, or follow-up notes to the top or bottom of a file.
  - **No inline changelog accumulation.** Do not narrate version or protocol progression inside
    concept docs (avoid `"In 0.1.3..."`, `"From 0.2.0..."`, `"Until 0.1.2..."`, `"Protocol 1.11
    adds..."`); historical progression belongs solely in `version-history.md`.
  - **No `PLAN.md` internal IDs.** Never cite `PLAN.md` section numbers, milestone IDs, or work
    package codes (`PLAN.md §16.2`, `M0`, `M6`, `B09`, `B14`, `§20.2`) inside `README.md` or `doc/`.
    Invariant IDs (`INV-01`…`INV-15`, defined in `architecture.md`) and verification test IDs
    (`S01`…`S21`, `N01`…`N23`, `R01`…`R22`, `P01`…`P09`, defined in `acceptance.md`) are stable
    developer identifiers and may be referenced where helpful.
  - **`platform-notes.md`** summarizes per-platform OS mechanisms, automated and live verification
    coverage, and current known limitations — never dated lab-notebook run logs.
- **`doc/*/functions/INDEX.md`**: Strictly **one row per package or module** (`cmd/*`, `internal/*`,
  `locales`, `packaging/windows/setup`, `backend`, `backend/platform/*`, `protocol`,
  `patches/nextcloud`, `tools/*`), stating its responsibility and primary entry declarations. Never
  add multi-package rows, per-`.cpp`-file rows, or commit-scoped rows; merge new declarations into
  their owning package or module row.
- **`PLAN.md`**: Active plan (written in Chinese with the user), never copied into `doc/` or
  `README.md`. Its design decisions change only when the user decides; record a deviation you need
  as a question to the user, not as a silent edit. When a milestone is done, move its long-lived
  contracts into the concept docs and shrink completed plan sections to a pointer. When the plan is
  complete, delete `PLAN.md`.
- **`doc/*/version-history.md`**: Add a `## X.Y.Z` entry for each release (parsed directly by
  `.github/workflows/release.yml`), recording checked upstream versions (including `"checked,
  unchanged"`). Documentation-only commits do not bump versions or create tags.

### Synchronization, anchors, and bilingual parity

- Any change to a behavior, a data format, the IPC protocol, the Control DB schema, an upstream
  patch, or a user-visible feature updates the affected docs and the `functions/INDEX.md` row in
  the **same commit**.
- Preserve existing section heading anchors referenced by source comments, `version-history.md`, or
  sibling docs (or update all incoming links in the same commit).
- Every language directory under `doc/` (currently `en-us` and `zh-cn`) mirrors the others exactly:
  identical file names, heading counts, table row counts, and byte-identical fenced code blocks.
  `doc/en-us/` is authoritative: translate updates into natural, idiomatic prose in every language
  directory in the same commit per `doc/en-us/translation-guide.md`, adding new domain terms to its
  glossary. `go run ./tools/checkdocs` must pass.

## Division of work and repository layout

Two kinds of agents work here, following `PLAN.md` §17–§19:

- The **backend agent** owns SyncD (`backend/`), the upstream snapshot and its patches
  (`third_party/nextcloud/`, `patches/nextcloud/`), `build-lock.json`, the protocol (`protocol/`),
  C++ tests, and packaging (`packaging/`, `tools/package*`). SyncD supports modern cloud-file
  frameworks through `backend/platform/<os>/`: the Windows Cloud Files API (`CFAPI`) is enabled on
  Windows, while macOS File Provider remains future work (`available() == false` on macOS).
- The **frontend agent** owns the MyGo UI: the Go module at the repository root (`cmd/`,
  `internal/`, `locales/`, `resources/`), its layout, and its native desktop views.
- The interface talks to SyncD through `internal/syncd` (`Remote` by default, or `syncd.Mock` when
  `NEXTCLOUD_MYGO_MOCK=1` is set). The Mock's tests encode invariants SyncD must preserve as well
  (a folder's own pause survives Resume all, a deletion decision is answered once, an update waits
  for a safe point). Where the protocol evolves, update `protocol/`, `backend/`, `internal/syncd`,
  and `internal/gui` coherently.
- `protocol/` is the **only** interface between UI and SyncD. Any change to a method, event, error,
  or field meaning updates the JSON Schemas, examples, shared fixtures, both sides' contract tests,
  and the protocol version in one change set; neither side reaches past it.

Repository path mapping relative to `PLAN.md` §19.1:

| `PLAN.md` path | Repository path | Why |
|---|---|---|
| `vendor/nextcloud/` | `third_party/nextcloud/` | A root `vendor/` would switch the Go module into vendor mode |
| `frontend/` | Root Go module (`cmd/`, `internal/`, `locales/`) | `mygo build` and shared Go tooling expect the module at the root |
| `docs/*.md` (audits, feasibility) | `doc/en-us/*.md`, mirrored in `doc/zh-cn/` | Single mirrored documentation tree |
| `docs/decisions/`, `docs/validation/` | `doc/en-us/architecture.md`, `doc/en-us/platform-notes.md` | Same |

Everything else (`backend/`, `patches/`, `protocol/`, `packaging/`, `build-lock.json`) keeps its
direct path.

## Code, SyncD, and UI authoring rules

**Function Explanation Layer.** Every function, method, and significant type carries a doc comment
(Go doc comments; `///` on C++ declarations in headers) whose first sentence states its purpose in
declarative style (`"Observe records …"`). Non-trivial declarations add concise lines as needed:

- `Inputs:` important parameters only
- `Returns:` what the caller receives
- `Side effects:` state, file, network, process, or UI effects
- `Notes:` assumptions, edge cases, invariants (name the `INV-xx` a check enforces)

Keep comments accurate in the same change as the code: they are the third layer of the reading
order, and a stale comment leads to a wrong change.

**Code guidelines** (shared across MyApps projects):

- **Do not over-scope:** Make only the changes requested or clearly necessary; no speculative
  features, flags, or configurability, and no empty packages or directories waiting for later work.
- **Do not over-abstract:** No interface with a single implementation, no builders for simple
  objects, no helpers for one-time operations; fewer cohesive files beat many thin wrappers; keep
  implementation details private.
- **Do not over-defend:** Validate at true boundaries — the Named Pipe / Unix socket, server
  responses, files and databases read from disk, OS callbacks — and trust internal callers.
- **Use current language versions idiomatically:** Latest Go (generics where they remove
  duplication); C++ at the standard the current Nextcloud Desktop release uses, with Qt idioms
  where Qt objects are involved (parent ownership, signals and slots, `QPointer` for objects that
  may disappear).
- **Name concisely;** reuse existing helpers and conventions; when removing code, remove it
  completely.

**Upstream code.** Keep the Nextcloud Desktop snapshot (latest release tag) unmodified under
`third_party/nextcloud/`. Every change to it must be a minimal, explained patch in
`patches/nextcloud/`, listed in application order with its SHA-256 hash and rationale in
`build-lock.json`. Never rename, reformat, or reorganize upstream code. Prefer adapting in
`backend/` over patching upstream.

**SyncD threading.** Accounts, `SyncEngine`, network access managers, and the switch state machine
live exclusively on the control thread. Pipe/socket I/O, network notifications, and OS callbacks are
queued to the control thread and carry their generation or epoch; never call a Qt object from
another thread. Maintain strictly one SQLite connection per thread.

**Tests.** Nextcloud-MyGo requires automated tests (`PLAN.md` §20), overriding the MyApps default
of writing tests only on request. Write table-driven tests protecting product contracts, security
boundaries, and error-prone logic; run time-dependent logic (scheduling, scoring, backoff,
switching) on a controllable clock; give every fixed bug a regression test; and name the invariant
(`INV-xx`) or verification case (`Sxx`, `Nxx`, `Rxx`, `Pxx`) a test covers. Do not write tests for
UI wording, private internal state details, or one-off evidence collection. An HTTP mock never
stands in for real WebDAV, locking, or chunked-upload behavior in an acceptance claim.

**UI, localization, and naming conventions:**

- MyGo UI code follows `.agents/skills/mygo-maintenance`: views are functions of reactive state
  (regions/signals), elements are never stored, background results reach the view through main-thread
  dispatch (`Window.Update` / `App.later`), and list items use stable identity keys.
- Interface copy is written in plain language for everyday users. Never surface internal error
  codes, operation IDs, epochs, hashes, or internal paths in the main interface; technical details
  belong only in **Settings › Diagnostics** and exported support bundles.
- All interface strings go through the ARB catalogs (`locales/*.json`); `go tool mygo i18n check`
  must pass.
- The user-facing product name is **Nextcloud MyGo** (window title, tray/menu bar, About, setup,
  Start menu shortcut, Apps list, `.app` bundle, release material). Technical identifiers keep
  **Nextcloud-MyGo** (repository, Go module path, executables, install and data directories,
  pipe/socket and mutex names, registry keys, Keychain service, Cloud Files provider ID, and
  package manifest). The application icon is the Nextcloud icon taken from the current upstream
  release, with its exact source path documented in `doc/en-us/third-party.md`.

## Working with shared Go modules

Use the public `github.com/YuanZhe-99/MyGo-UI` packages at the version in `go.mod`. Read
`doc/en-us/architecture.md` and `doc/en-us/functions/INDEX.md` in the module directory printed
below. The separate `third_party/nextcloud` Git submodule follows the upstream patch procedure.

- Follow `internal/gui/titlebar.go` for `chrome.WindowButtons` and `chrome.ScrimWindowButtons`,
  `network.go` for `forms.FormDialog`, `app.go` for `tray`, and `connection_test.go` for `uitest`.
  Pass the owning window, localized captions, icons, and actions. Keep controls reusable across
  pages.
- Keep connection guidance and retry choices in `internal/gui`, authenticated IPC in
  `internal/syncd`, and engine recovery in SyncD. Preserve the per-user process model and its
  pairing checks. Do not add a privileged helper or copy shared controls into this app to work
  around a library defect.

For a clean checkout or upgrade, set `GOWORK=off`, clear `GOFLAGS`, run
`go get github.com/YuanZhe-99/MyGo-UI@vX.Y.Z` with the chosen published tag, and run `go mod tidy`:

```bash
export GOWORK=off GOFLAGS=
go mod download
go mod verify
go list -m -f '{{.Path}} {{.Version}} {{.Dir}} {{.Replace}}' github.com/YuanZhe-99/MyGo-UI
go test -mod=readonly -count=1 ./internal/gui ./internal/syncd
```

For shared fixes, add a regression test in the library repository first and use an external
`go.work` for local trials while keeping the module cache read-only. With release authorization,
publish the dependency on both remotes and verify branch and tag CI before recording `go.mod` and
`go.sum` here. Confirm `<nil>` for `.Replace`, run [Verification](#verification) with a matching
SyncD, inspect both languages, and verify the packaged MIT license. A skipped real-IPC test still
requires running the native test tier.

## Behavior contract

Do not change any of these invariants without an explicit decision from the user (`doc/en-us/architecture.md`
and, while active, `PLAN.md` §3 `INV-01`…`INV-15` and §19.4 forbidden shortcuts bind every change):

- **Priorities are fixed:** data integrity > credential and server-identity safety > recovery and
  endpoint switching > native ARM64 > interface > system integration. Native ARM64 is a mandatory
  release gate, never an afterthought.
- **Reuse the upstream engine.** Discovery, reconcile, propagation, and the sync journal come from
  Nextcloud Desktop. The UI never implements WebDAV sync, and SyncD never writes its own
  replacement for them.
- **The journal is sacred.** Strictly one writer per sync root; its path and the folder's identity
  never depend on the active endpoint; errors are never "fixed" by deleting, rebuilding, or
  hand-editing a journal, or by forcing a full resync.
- **Credentials go only where they were allowed.** Exclusively to an exact HTTPS origin and
  installation path the user explicitly acknowledged, over verified TLS; never to an unknown or
  downgrade redirect; never in IPC, logs, diagnostics, or the Control DB. TLS checks are never
  disabled. The UI never sees an app password.
- **Reachable is not trusted.** An endpoint serves an account only after its user UID, capabilities,
  and DAV folder namespaces (`oc:id`) are verified; identity or TLS failures are hard blocks
  (quarantines) that no score overrides; trust is never inferred from Wi-Fi SSIDs, matching user
  names, or server versions.
- **Switch only at a proven quiescent boundary.** Every running sync cycle and on-demand hydration
  uses one immutable endpoint epoch; late completions or probes from an old epoch never mutate the
  new one. All folders of an account switch together.
- **Unknown is not failed, and offline is not empty.** An unconfirmed remote write is recovered by
  remote rediscovery rather than blind replay; an unreachable server, unavailable state, or
  unreadable folder never reads as "no files" or healthy green status.
- **Destructive changes wait for the user** whenever deletion protection or vanished external-mount
  guards trip; automatic recovery never undoes a user's pause, accepts a changed certificate, or
  extends the trusted address list.
- **The UI is a pure client.** It interacts solely through the IPC contract: no reading sync
  journals, the Control DB, or the OS credential store, and no independent endpoint selection logic.
  Closing the window never stops sync; stopping sync is an explicit `daemon.shutdown` call.
  Mutations are idempotent by `operationKey`.
- **Native means native.** ARM64 packages on Windows and macOS contain only native ARM64 binaries,
  DLLs, frameworks, and dylibs (with Microsoft's ARM64X Visual C++ runtime as the sole documented
  Windows exception), verified by `tools/pkg check` and executed on native ARM64 hardware; no x64
  components and no silent fallback to ARM64EC or universal fat binaries.
- **Separate from the official client.** Independent configuration directories, IPC names, Keychain
  and Credential Manager entries, Cloud Files provider ID, Explorer navigation entries, install
  identity, and update channel; never take over a folder another client manages, the official
  client's accounts, `nc://`, or its file associations.
- **Default security posture.** Runs strictly as a per-user background process — never as a
  `LocalSystem` service or `root` daemon, and never elevated at runtime. Automatic updates stay off
  by default and only operate when built with a trusted signing key.
- **Never claim more than was verified;** unverified capabilities remain advertised as unsupported.

## Upstream versions

**Go, MyGo, and Nextcloud are never pinned to old branches: every change set checks and follows
their latest stable releases:**

- **Go**: latest stable release (`go` directive in `go.mod`, checked via
  `https://go.dev/dl/?mode=json`).
- **MyGo**: latest tag (`go list -m -versions github.com/egoist/mygo`), migrating UI code per
  `.agents/skills/mygo-maintenance`.
- **Nextcloud Desktop**: latest stable release tag
  (`git ls-remote --tags https://github.com/nextcloud/desktop`) for the unmodified submodule at
  `third_party/nextcloud/`.
- **Nextcloud Server**: latest stable release tag (plus the latest release of the previous supported
  major) for real-server integration suites (`git ls-remote --tags https://github.com/nextcloud/server`).

`build-lock.json` is an audit record of what each build actually used (tags, commits, ordered patch
SHA-256 hashes, and native Qt / QtKeychain / OpenSSL / SQLite / KDE / libp11 / toolchain versions),
not a version freeze. Advancing `third_party/nextcloud/` re-applies every patch in
`patches/nextcloud/` (retiring any patch upstream merged) and re-runs the URL/origin, credential,
quiescent-boundary, deletion-protection, and journal-compatibility checks before anything else; a
release waits until they pass rather than falling back to an older upstream. Record all checked
versions (including `"checked, unchanged"`) in `doc/*/version-history.md` at release time and keep
the tracked version table in `doc/*/README.md` current.

## Verification

```bash
gofmt -l cmd internal tools packaging
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo i18n check
go run ./tools/checkdocs
```

- Run the native SyncD and patched-upstream build and test suites (`tools/build-upstream*`,
  `tools/build-syncd*`, `tools/test-all.ps1` on Windows x64 and ARM64, `tools/test-all-macos.sh` on
  macOS ARM64; see `doc/en-us/development.md`) whenever C++, CMake, patches, or IPC contracts
  change. Both upstream test builds and service contract builds must execute tests; `"no tests
  executed"` is never a pass.
- Run against a real Nextcloud test instance (latest stable server release and previous supported
  major) whenever a change touches sync, login, endpoints, or switching, and record the server
  versions used. Credentials and test environment variables stay in the user's terminal or ignored
  `.dev/`, never in committed files.
- Exercise the real Go ↔ C++ Named Pipe / Unix domain socket (`SYNCD_TEST_EXE`) whenever a change
  touches `protocol/`, `internal/syncd`, or IPC handling. Inspect rendered screenshots
  (`SCREENSHOT_DIR`) or the native window across themes and languages whenever a change touches UI
  layout.
- Verify every packaged executable, DLL, framework, and dylib with `go run ./tools/pkg check` when
  a change touches build scripts or packaging.
- **Never claim "verified" without executing the check;** state clearly what ran, on which OS and
  architecture, and what could not be run locally.

## Release, versioning, and git policy

### Version bumps and release sequence

The single product version lives in `internal/version/version.go` (`Version`), must match
`mygo.json` (enforced by unit tests), and must match `project(NextcloudMyGoSyncD VERSION …)` in
`backend/CMakeLists.txt` (enforced by packaging and `release.yml`). The UI and SyncD are released
only together as one verified combination.

For completed milestones and incremental releases, propose the SemVer bump (`0.0.1` patch increment
per completed milestone/fix release, or `0.1.0` minor bump for major platform/architecture additions
as confirmed by the user); documentation-only commits do not bump the version or create a tag.

Do not bump versions or create tags during ordinary work until the user explicitly confirms the
release version and authorizes pushing. Once confirmed:

1. Set the version in `internal/version/version.go`, `mygo.json`, and `backend/CMakeLists.txt`.
2. Re-check `git fetch` (`origin` and `github`) and all upstream versions (Go, MyGo, Nextcloud
   Desktop, Nextcloud Server), and re-run full [Verification](#verification).
3. Commit, including the new `doc/en-us/version-history.md` section (`## X.Y.Z`) and its
   `doc/zh-cn/` mirror.
4. Create an annotated tag `vX.Y.Z`.
5. Push **the commit first**, then the tag, to both `origin` and `github`. Pushing a `v*` tag to
   `github` triggers `.github/workflows/release.yml` to build, verify, sign updates, and publish
   the release artifacts.

Signing keys and certificates live exclusively in GitHub Secrets and the maintainer's offline copy.

### Agent co-author attribution

An agent that made a real, material contribution to a commit may add its own accurate
`Co-authored-by:` trailer. Attribution is strictly per commit: do not add an agent merely because it
reviewed, observed, or continued another agent's work, and never copy a trailer automatically from
an earlier commit. When multiple agents materially contributed, include one accurate trailer each.
Use the agent's actual documented identity; never invent a provider, model, name, or email.
Approved examples are `Co-authored-by: Codex <noreply@openai.com>` and, for Claude Code,
`Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` with the model name replaced by the actual
model that performed the work.

### Remotes, secrets, and licensing

- `origin` → `<local_gitea_address>` (private Gitea)
- `github` → `git@github.com:YuanZhe-99/Nextcloud-MyGo.git` (public; runs CI and releases)

Determine the repository path dynamically from the runtime workspace; never hardcode a
machine-specific absolute path in committed files.

- **Masking and public-repo hygiene:** Always write the `origin` URL literally as
  `<local_gitea_address>` in committed files and reports. Never write the underlying hostname or
  port anywhere in the repository. Because `github` is public, committed files must never name
  private repositories, machines, servers, accounts, or where keys are stored; keep private test
  server URLs and usernames out of fixtures and logs.
- **Never commit:** secrets, app passwords, signing keys or certificates, `.dev/`, `build/`,
  backend build trees, sync journals or Control DBs from test runs, or machine-specific state.
- **Licensing and trademarks:** Nextcloud-MyGo is licensed under **GPL-3.0** (`LICENSE`),
  compatible with Nextcloud Desktop's **GPL-2.0-or-later** code. Vendored upstream files keep their
  original file-level license headers; binary releases ship complete license texts,
  `THIRD_PARTY_NOTICES.md`, `SOURCE.txt`, and build patches (`patches/nextcloud/`). MyGo and
  `MyGo-UI` MIT licenses are recorded separately. Nextcloud and the Nextcloud icon are trademarks of
  Nextcloud GmbH.
