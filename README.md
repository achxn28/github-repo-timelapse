# GitHub Time-Lapse

GitHub Time-Lapse reconstructs the file tree at any commit along a public GitHub repository's default branch. You can inspect it in the browser or from the command line.

[Watch the 28-second demo](docs/timeline-demo.webm?raw=true) to see mdBook’s history in the treemap and growing tree.

For local production setup and persistent storage, see [Deployment](docs/deployment.md).

## Run the web app

Install Go 1.25 or newer, Node.js 20.9 or newer, and Git. Start the API from the repository root.

```sh
go run ./cmd/timelapse-api
```

In a second terminal, start Next.js.

```sh
npm --prefix web ci
npm --prefix web run dev
```

Open [the local web app](http://127.0.0.1:3000/) and submit a public GitHub repository. Select a commit to see its file sizes and language colors, then select a rectangle or an inspector entry to inspect it. Zero-byte files are listed in the inspector.

Drag the timeline or use its arrow keys to seek. Play advances by commit, with one second between loaded commits at 1×. You can pause, restart, or choose 0.5×, 2×, and 4×. The treemap highlights changes from the selected commit's first parent and preserves file identity through Git-detected renames. History trends and commit statistics use blob bytes. Recorded authors count distinct recorded names.

Both views share a six-state browser cache for the current analysis. Playback requests one commit ahead. The cache is cleared when you start another analysis or reload the page.

Choose **Tree** to watch the repository grow. Trunk width scales with total bytes and is normalized to the largest state in the analysis. Branches grow with their descendant file counts. Up to eight top-level folders get fixed branch positions based on their peak file counts across the history. Root files appear at the crown. Additional folders remain available under **Other folders**. Click a branch or its entry to inspect that folder in the treemap at the same commit.

The Go API listens on loopback port 8080. Next.js forwards its same-origin `/api` requests there. Set `TIMELAPSE_API_ORIGIN` before starting Next.js if you change the API port with `-port`. The API processes one analysis at a time and retains up to four live job IDs. After an API restart, submit the same repository to reopen it from SQLite with a new job ID.

Completed histories are stored in `github-time-lapse/analyses.sqlite` under your OS user configuration directory. Change the location with `go run ./cmd/timelapse-api -db /path/to/analyses.sqlite`. The database keeps the latest compatible analysis per repository, keyed by canonical repository with its default branch, tip, and schema version recorded. The tab shows the analyzed tip and when it was last checked.

**Recently analyzed** lists up to six saved repositories on the landing page, ordered by when their tips were last checked. Select an entry to reopen it from SQLite. A missing or unreadable entry returns an error so opening a recent repository never triggers a clone.

**Refresh analysis** checks the default branch and tip on GitHub. An unchanged tip updates the check time and reuses the saved history. A changed tip is cloned and replaces the saved history after analysis succeeds. Snapshot trees are rebuilt from stored deltas as needed. Saved payloads are limited to 256 MiB in total, with older entries pruned first. SQLite can retain free pages for reuse.

The API requests a snapshot every 50 commits by default. Run `go run ./cmd/timelapse-api -snapshot-interval 100` to change that interval, or use `-snapshot-interval 0` to replay from the root.

The [OpenAPI specification](docs/openapi.yaml) covers job submission and polling, repository metadata, paginated commits, commit changes, reconstructed trees, and history statistics. API commit indices start at 0. The web app and CLI show commit numbers starting at 1. JSON replaces invalid UTF-8 bytes with the Unicode replacement character. Use the CLI if you need to inspect the original escaped path bytes.

## Run the CLI

Install Go 1.25 or newer and put Git on your PATH. Run these commands from the repository root.

```sh
go run ./cmd/timelapse octocat/Hello-World
go run ./cmd/timelapse -list https://github.com/octocat/Hello-World
go run ./cmd/timelapse -commit 1 https://github.com/octocat/Hello-World.git
go run ./cmd/timelapse -h
```

The default view shows the latest commit, its file changes, and the directory tree with byte totals. Commit numbers start at 1, with the oldest commit first. The CLI quotes names and messages so tabs, newlines, and other unusual bytes stay identifiable.

## How it works

- `internal/gitstore` validates GitHub inputs and acquires a temporary bare repository. It uses Git CLI subprocesses with explicit arguments, isolated configuration, and context deadlines. It pins the default branch tip and deletes the temporary clone when analysis ends.
- Extraction walks the default branch's first-parent chain from root to tip. Each delta compares a commit with its first parent, so work from a merged branch enters the timeline at the merge. Git identifies renames heuristically. Blob sizes are measured in bytes, and repeated blob IDs share metadata.
- `internal/model` contains the data types and language mappings. Known filenames and extensions classify text files. The binary check looks for a NUL byte in the first 8,000 bytes. Symlinks contribute their stored target text's byte size. Submodule references appear as zero-byte leaves.
- `internal/analysis` applies each delta to a path map and a directory tree. Only affected ancestors are updated. Empty directories are pruned, and child names are sorted when the tree is exported. The API builds private snapshots during its existing pass for history statistics. Each seek copies the closest snapshot at or before the target and applies the remaining deltas. The one-shot CLI replays from the root through the requested commit.

## Limits

- The CLI accepts public repositories on `github.com`. Use the current repository URL if GitHub has moved it. Cloning uses HTTPS with redirects disabled. A repository must have a default branch with at least one commit.
- The default job deadline is five minutes. Cloning has a two-minute ceiling, and subsequent Git commands have a 30-second ceiling. Set a shorter overall deadline with `-timeout`.
- The temporary clone defaults to 128 MiB on disk. Override it with `-max-clone-bytes`. The directory is checked during cloning and after it finishes. Disk use can briefly exceed the budget between checks.
- Extraction caps history at 10,000 first-parent commits, 250,000 file changes, and 64 MiB each for commit and diff metadata. Reconstruction caps a state at 10,000 file leaves. Blob contents are streamed and discarded after the binary probe, so large historical blobs still consume I/O.
- Each prepared history retains at most 80,000 file and directory entries across its snapshots. When necessary, the builder doubles the interval and releases the snapshots between the newly spaced checkpoints. A state too large for the entire snapshot budget is skipped.

## Verification

```sh
gofmt -l cmd internal
go vet ./...
go test ./...
npm --prefix web test
npm --prefix web run build
go test ./internal/analysis -run '^$' -bench '^BenchmarkPhase1$' -benchmem -benchtime=10x
```

Tests build synthetic Git repositories locally and compare reconstructed paths, modes, object IDs, and sizes with Git's own tree and object metadata. They also compare sequential playback with seeks across the same history.

### Sequential benchmark baseline

One 10-iteration run on macOS arm64 with an Apple M4, Go 1.25.13, and Git 2.55.0 produced these results. Each fixture starts with files spread over 16 directories and changes one file per subsequent commit.

| Fixture | Extract history | Extract and reconstruct tip | Seek across history | Go allocation per seek |
| --- | ---: | ---: | ---: | ---: |
| Small, 32 files and 8 commits | 42.84 ms | 40.52 ms | 27.93 µs | 28,944 B |
| Medium, 512 files and 96 commits | 88.85 ms | 89.46 ms | 336.83 µs | 391,824 B |

The runs time each operation independently and exclude fixture creation and cloning. Allocation counts cover Go allocations and exclude Git process memory.

### Snapshot benchmark

```sh
go test ./internal/analysis -run '^$' -bench '^BenchmarkSnapshots$' -benchmem -benchtime=1s -count=3
```

Medians from three runs on macOS arm64 with an Apple M4 and Go 1.25.13. The synthetic fixture adds 5,000 files over its first 100 commits, then edits 16 files per commit through commit 1,000. The seek loop cycles through indices in steps of 347.

| Requested interval | Prepare history | Prepare allocations | Seek | Seek allocations | Retained snapshot entries |
| --- | ---: | ---: | ---: | ---: | ---: |
| Disabled | 8.49 ms | 4.01 MiB/op | 5.69 ms | 3.00 MiB/op | 0 |
| 50 commits | 15.12 ms | 22.81 MiB/op | 0.74 ms | 1.17 MiB/op | 50,520 across 10 snapshots |

The budget widened the effective interval to 100 for this fixture. The seek benchmark times state reconstruction and excludes Git extraction, JSON encoding, and browser rendering. Allocation figures report total Go allocations per operation. Retained entries count file and directory metadata records.

A loopback HTTP comparison on `rust-lang/mdBook` used 1,516 commits ending at `656301c9210f3efd5f9434f360fff854a01c6ec5`. After analysis completed, both server configurations returned byte-identical state responses at 20 evenly spaced commit indices. Median request time was 1.81 ms with `-snapshot-interval 0` and 0.63 ms with `-snapshot-interval 50`, including JSON and loopback HTTP.

### Client cache benchmark

Three runs against `golang/example` at `7f05d217867b2af52b0a28c6d1c91df97e1b5b39` used the same Go API and a loopback proxy that waited 120 ms on every state request. A Node harness exercised both production builds' API routes, reproducing the previous 80 ms seek debounce and using the new cache module for the comparison. Timings measure state delivery and exclude browser rendering.

| Workload | Before | With cache |
| --- | ---: | ---: |
| State requests for six alternating seeks from a loaded commit | 6 | 1 |
| Median time to load a previously visited state | 212 ms | Under 1 ms |
| Median interval between new states at 4× | 465 ms | 251 ms |
| State requests for six first-time playback frames | 6 | 6 |

### Browser benchmark

One before-and-after run in headless Chromium on an Apple M4 used a production build, the real Go API on loopback, and a fresh SQLite database for each run. Times are in milliseconds.

| Repository | First analysis, before → after | Saved open, before → after | First seek | Cached seek, median | Playback at 4×, median |
| --- | ---: | ---: | ---: | ---: | ---: |
| `octocat/hello-world` (2 commits) | 894 → 1,381 | 1,362 → 365 | 216 | 58 | 293 |
| `rust-lang/mdBook` (1,531 commits) | 1,858 → 1,864 | 1,359 → 387 | 143 | 67 | 258 |

The saved open uses a new browser page and submits the same repository against the warm SQLite cache. The first seek jumps from the latest commit to the oldest commit. Cached seeks alternate between those two commits. Submit and seek timings include browser input and paint. Playback measures the interval between loaded commit views, with one sample for Hello World and six for mdBook. First-analysis timings include a live GitHub clone and vary with network conditions.

The job poll now starts at 100 ms and backs off to 650 ms. That cuts the delay when SQLite already has the analysis and preserves the previous polling interval for long-running jobs.

To repeat the measurement, start the API in one terminal with an empty SQLite database.

```sh
go run ./cmd/timelapse-api -db "$(mktemp -d)/benchmark.sqlite"
```

In a second terminal, install Chromium and start the production web app.

```sh
npm --prefix web ci
(cd web && npx playwright install chromium --only-shell)
npm --prefix web run build
npm --prefix web run start -- --hostname 127.0.0.1 --port 3183
```

Run `node web/e2e/measure.mjs` in a third terminal.
