# GitHub Time-Lapse

GitHub Time-Lapse reconstructs the file tree at any commit along a public GitHub repository's default branch. You can inspect it in the browser or from the command line.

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

The Go API listens on loopback port 8080. Next.js forwards its same-origin `/api` requests there. Set `TIMELAPSE_API_ORIGIN` before starting Next.js if you change the API port with `-port`. The API processes one analysis at a time and retains the four most recent jobs in memory. Restarting the API clears those jobs.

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
- `internal/analysis` applies each delta to a path map and a directory tree. Only affected ancestors are updated. Empty directories are pruned, and child names are sorted when the tree is exported. Seeking creates a fresh state and replays deltas from the root. Periodic snapshots and persistent caching are scheduled for a later phase.

## Limits

- The CLI accepts public repositories on `github.com`. Use the current repository URL if GitHub has moved it. Cloning uses HTTPS with redirects disabled. A repository must have a default branch with at least one commit.
- The default job deadline is five minutes. Cloning has a two-minute ceiling, and subsequent Git commands have a 30-second ceiling. Set a shorter overall deadline with `-timeout`.
- The temporary clone defaults to 128 MiB on disk. Override it with `-max-clone-bytes`. The directory is checked during cloning and after it finishes. Disk use can briefly exceed the budget between checks.
- Extraction caps history at 10,000 first-parent commits, 250,000 file changes, and 64 MiB each for commit and diff metadata. Reconstruction caps a state at 10,000 file leaves. Blob contents are streamed and discarded after the binary probe, so large historical blobs still consume I/O.

## Verification

```sh
gofmt -l cmd internal
go vet ./...
go test ./...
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
