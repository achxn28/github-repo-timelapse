# GitHub Time-Lapse
## Product Requirements Specification — Version 1.0

### 1. Product Overview

Build a web application that allows users to visualize the evolution of a GitHub repository throughout its commit history.

Users should be able to enter a public GitHub repository URL and watch an interactive, animated representation of its file structure change over time.

The application should communicate:

- How a codebase grows and changes.
- Which files and directories are added, modified, or removed.
- How the distribution of programming languages evolves.
- When significant changes occur.
- How individual contributors shape a repository.

The initial visualization will be a hierarchical treemap. Additional visualization modes, including an animated directory tree, will be introduced later.

### 2. Technology Stack

**Frontend**
- Next.js App Router
- React
- TypeScript
- Tailwind CSS
- shadcn/ui
- D3.js for visualization and layout algorithms

**Backend**
- Go
- Go standard library `net/http` for the HTTP API
- Git CLI through Go standard library `os/exec` for repository operations
- Go types and explicit validation for API requests and responses

**Storage**
- Local repository cache for development
- SQLite for persistent analysis metadata and caching
- Consider PostgreSQL or object storage later if deployment requires it

**Testing**
- Go standard library `testing` for backend tests and benchmarks
- Vitest for frontend utility functions
- Playwright for essential end-to-end workflows

Keep the frontend and backend independently organized with a clearly defined API contract.

### 3. Core User Experience

#### Landing Page

Provide a minimal landing page containing:

- Application name and short description.
- GitHub repository URL input.
- Analyze Repository button.
- Several example repositories.
- Recently analyzed repositories, when available.

The primary interaction should be entering a repository URL and immediately initiating analysis.

#### Analysis Screen

While a repository is being processed, display meaningful progress stages:

1. Validating repository.
2. Cloning repository.
3. Extracting commit history.
4. Processing file changes.
5. Preparing visualization.

Display actual processing progress when measurable. Do not use fabricated progress percentages.

Provide understandable error messages for invalid URLs, inaccessible repositories, processing failures, and repositories exceeding supported limits.

#### Visualization Screen

The main screen should contain:

- Repository information header.
- Large interactive visualization canvas.
- Playback controls and timeline.
- Current commit information.
- Repository statistics.
- Optional file or directory inspection panel.

The visualization should occupy most of the available screen space.

### 4. Repository Analysis Engine

The backend is responsible for reconstructing repository history and producing visualization-ready data.

#### Repository Input

Initially support public GitHub repositories.

Accept:

- `https://github.com/owner/repository`
- `https://github.com/owner/repository.git`
- `owner/repository`

Normalize all supported input formats into a canonical repository identifier.

Reject unsupported protocols, malformed URLs, and arbitrary filesystem paths.

#### Repository Acquisition

Use Git to clone the repository into a controlled temporary or cached directory.

Requirements:

- Retrieve the commit history necessary for analysis.
- Avoid unnecessary working-tree operations.
- Never execute code contained in the repository.
- Prevent arbitrary command injection.
- Enforce repository size, execution time, and storage limits.
- Clean up incomplete or failed analysis jobs.

Private repositories are outside the scope of the MVP.

#### Commit Extraction

Analyze commits along the first-parent history of the repository's default branch.

Extract:

- Commit hash
- Parent commit hash
- Author name
- Author timestamp
- Commit message
- Changed files
- File change types
- File sizes where applicable

Use parent-to-child ordering rather than sorting solely by author timestamps.

Document that the initial version represents the default branch's first-parent history, rather than every commit across every branch.

#### File Change Processing

Support the following change types:

- Added
- Modified
- Deleted
- Renamed

Each file should be represented by its repository-relative path.

Track file sizes in bytes and identify programming languages using extensions or established filename mappings.

Binary files may be included in size calculations but should not be treated as source code.

Handle empty files, unusual filenames, nested directories, and merge commits correctly.

### 5. Repository State Reconstruction

Represent the repository as a hierarchical directory tree.

Each node should contain:

- Name
- Full path
- Node type (file or directory)
- Size in bytes
- Programming language, if applicable
- Child nodes, if applicable

Directory sizes should equal the aggregate size of their descendants.

Maintain a mapping between file paths and file metadata.

Apply commit changes incrementally:

- Added files create new nodes.
- Modified files update existing nodes.
- Deleted files remove existing nodes.
- Renamed files move or rename existing nodes.
- Empty directories are removed.
- Directory sizes are recalculated as necessary.

Avoid checking out the entire repository at every commit.

The analysis engine should produce accurate repository states while minimizing repeated Git operations and memory consumption.

### 6. Snapshot and Delta Architecture

Do not store a complete copy of the repository tree for every commit.

Instead, use a combination of:

- Periodic full snapshots.
- Incremental commit deltas.
- On-demand state reconstruction.

For example, store a complete snapshot every 50 commits and store file changes between snapshots.

When requesting a specific commit state:

1. Identify the nearest preceding snapshot.
2. Load the snapshot.
3. Apply subsequent deltas.
4. Return the reconstructed state.

The snapshot interval should be configurable.

Benchmark alternative snapshot intervals later to evaluate trade-offs between storage consumption and reconstruction latency.

### 7. Treemap Visualization

The initial visualization should display the repository as a hierarchical treemap.

#### Visual Encoding

- Each rectangle represents a file.
- Nested groups represent directories.
- Rectangle area represents file size in bytes.
- Color represents programming language.
- Directory boundaries communicate repository structure.

Use a consistent language color palette across the entire timeline.

#### Interactions

Support:

- Hover to inspect file metadata.
- Click to inspect a file.
- Click a directory to zoom into its contents.
- Navigate back to parent directories.
- Reset the visualization to the repository root.
- Highlight files changed in the selected commit.

#### Animations

When moving between commits:

- Added files appear.
- Deleted files disappear.
- Modified files resize or update their highlight.
- Unchanged files remain identifiable.

Use stable file identifiers and preserve visual continuity where possible.

Avoid unnecessary full re-renders.

The visualization should prioritize comprehensibility over elaborate animation.

### 8. Timeline and Playback

Implement a timeline representing the analyzed commit history.

Playback controls:

- Play
- Pause
- Previous commit
- Next commit
- Restart
- Seek to arbitrary commit
- Playback speed selection

Supported playback speeds:

- 0.5x
- 1x
- 2x
- 4x

Provide a draggable timeline scrubber.

Users must be able to jump to arbitrary commits without replaying the entire repository history.

The initial playback system may advance by commit rather than elapsed calendar time. A chronological playback mode can be introduced later.

Display:

- Current commit index
- Total analyzed commits
- Current commit date
- Commit message
- Author
- Short commit hash

### 9. Repository Statistics

Display statistics for the currently selected commit:

- Total files
- Total directories
- Total repository file size
- Programming language distribution by bytes
- Files added
- Files modified
- Files deleted

Provide additional cumulative metrics:

- Total analyzed commits
- Unique recorded commit authors
- Repository history duration
- File count over time
- Repository size over time

Do not label file size as lines of code.

Do not imply that recorded commit authors necessarily correspond to unique individual contributors without author identity normalization.

### 10. File Inspection Panel

Selecting a file should display:

- Filename
- Full repository-relative path
- Programming language
- File size
- Most recent modification
- Relevant commit information

Selecting a directory should display:

- Directory path
- Number of descendant files
- Aggregate size
- Language distribution

The MVP does not need to render complete historical source code.

A link to the corresponding GitHub file or directory at the selected commit may be provided.

### 11. Backend API

Implement the following core endpoints.

#### `POST /repositories/analyze`

Initiates analysis of a repository.

Request:

- Repository URL or identifier

Response:

- Analysis job ID
- Repository identifier
- Current job status

#### `GET /jobs/{job_id}`

Returns analysis progress.

Response:

- Status
- Current processing stage
- Progress, when available
- Error information, if applicable
- Repository analysis ID upon completion

#### `GET /repositories/{analysis_id}`

Returns repository metadata and analysis summary.

#### `GET /repositories/{analysis_id}/commits`

Returns paginated commit history.

Support offset or cursor-based pagination.

#### `GET /repositories/{analysis_id}/state/{commit_index}`

Returns the reconstructed directory tree at a selected commit.

#### `GET /repositories/{analysis_id}/commits/{commit_index}/changes`

Returns the file changes associated with a selected commit.

#### `GET /repositories/{analysis_id}/statistics`

Returns repository-wide historical statistics.

Use consistent response schemas and HTTP status codes.

Document endpoints in an OpenAPI specification.

### 12. Performance Requirements

The application should eventually handle repositories containing thousands of commits without reconstructing the complete history for every user interaction.

Implement:

- Incremental file state updates.
- Periodic snapshots.
- Cached reconstructed states.
- Paginated commit metadata.
- Frontend request cancellation during rapid timeline scrubbing.
- Prefetching of nearby commit states where appropriate.
- Efficient visualization updates.

Initially target repositories containing approximately 1,000 commits and 5,000 files or fewer.

These are provisional engineering targets, not guarantees.

Establish benchmarks for:

- Repository cloning time
- Commit extraction time
- Complete analysis time
- Snapshot storage requirements
- Random commit reconstruction latency
- Visualization rendering performance
- Memory consumption

Publish measured results using named repositories and reproducible test conditions.

Do not claim performance improvements without comparing measured results against a baseline.

### 13. Caching

Cache repository analyses using:

- Canonical repository identifier
- Analyzed branch
- Latest analyzed commit hash
- Analysis schema version

If an existing compatible analysis is available, reuse it rather than cloning and processing the repository again.

Provide a manual refresh option.

Incrementally updating cached analyses when new commits are introduced is a later optimization.

### 14. Visual Design

The application should resemble a modern developer tool rather than a conventional administrative dashboard.

Design principles:

- Dark theme by default.
- Large visualization canvas.
- Compact controls.
- Subtle borders.
- Monospaced typography for paths, hashes, and technical metadata.
- Consistent language colors.
- Minimal decorative elements.

The visualization itself should be the primary visual attraction.

Avoid excessive cards, gradients, rounded containers, and unrelated dashboard elements.

### 15. Security and Resource Management

Because users submit external repositories, treat repository contents and input URLs as untrusted.

Requirements:

- Restrict repository URLs to supported GitHub hosts and paths.
- Pass subprocess arguments as explicit argument arrays.
- Do not use shell interpolation.
- Never execute repository scripts, hooks, binaries, or build commands.
- Do not automatically initialize submodules.
- Prevent unsafe filesystem access.
- Apply analysis timeouts.
- Enforce storage and repository size limits.
- Restrict concurrent analysis jobs.
- Implement rate limiting before allowing unrestricted public access.

A public deployment should not expose an unrestricted Git cloning service.

### 16. Testing Requirements

Create small synthetic Git repositories with known histories.

Test:

- Initial commits.
- File additions.
- File modifications.
- File deletions.
- File renames.
- Nested directories.
- Empty files.
- Binary files.
- Merge commits.
- Arbitrary commit seeking.
- Snapshot reconstruction.
- Invalid repository input.
- Failed or interrupted analysis.

For selected commits, verify reconstructed repository states against Git's own tree and object metadata.

Test that sequential playback and arbitrary seeking produce identical repository states for the same commit.

### 17. MVP Acceptance Criteria

The MVP is complete when:

- A user can enter a valid public GitHub repository URL.
- The backend retrieves and processes its default-branch history.
- Repository states are reconstructed accurately.
- The frontend renders a hierarchical treemap.
- The treemap changes as the user navigates through commits.
- Playback can be started, paused, and restarted.
- Users can seek to arbitrary commits.
- Users can inspect files and directories.
- Basic repository statistics update with the selected commit.
- Common processing errors are handled clearly.
- The core reconstruction logic is covered by automated tests.
- Repository analysis limits prevent uncontrolled resource usage.

### 18. Development Phases

#### Phase 1 — Git Analysis Engine

- Initialize project structure.
- Implement repository URL validation.
- Implement repository cloning.
- Extract default-branch commit history.
- Extract file changes and metadata.
- Reconstruct repository states.
- Create synthetic test repositories.
- Verify reconstruction accuracy.

Do not prioritize frontend design during this phase.

#### Phase 2 — API and Basic Treemap

- Implement HTTP endpoints with Go's standard `net/http` package.
- Expose analysis jobs and commit states.
- Build a minimal Next.js interface.
- Render a hierarchical D3 treemap.
- Add file and directory inspection.

#### Phase 3 — Interactive Time-Lapse

- Add playback controls.
- Add timeline scrubbing.
- Animate file changes.
- Display commit metadata.
- Add repository statistics.
- Implement loading and error states.

#### Phase 4 — Performance Engineering

- Introduce periodic snapshots and deltas.
- Optimize reconstruction algorithms.
- Add caching and prefetching.
- Benchmark against increasingly large repositories.
- Profile CPU and memory usage.
- Document architectural trade-offs.

#### Phase 5 — Deployment and Documentation

- Determine appropriate hosting for the frontend and backend.
- Implement public-facing resource protections.
- Deploy the application.
- Publish technical documentation.
- Record a demonstration video.
- Document benchmark results and known limitations.

### 19. Future Features

These features are explicitly outside the initial MVP.

#### Animated Tree Visualization

Represent the repository as a visually expressive tree:

- Trunk represents the repository.
- Branches represent directories.
- Leaves represent files.
- Branch growth reflects directory expansion.
- Colors represent programming languages.
- Animations represent additions, changes, and deletions.

Reuse the existing repository analysis engine.

#### Additional Features

- Branch comparison.
- Complete commit DAG visualization.
- Contributor activity visualization.
- Historical source code inspection.
- Commit heatmaps.
- Side-by-side repository comparisons.
- Language evolution charts.
- Animated export to video or GIF.
- Incremental repository synchronization.
- Private repository support.
- Alternative visualization layouts.

Implement these only after the core application works reliably.

### 20. Final Project Objective

Build more than a visual wrapper around GitHub's API.

The project should demonstrate:

- Git history processing.
- Hierarchical data structures.
- Incremental state reconstruction.
- Algorithmic optimization.
- Backend API design.
- Interactive data visualization.
- Testing and performance benchmarking.
- Deployment and resource management.

The final product should make large, complex repository histories understandable through an interactive visual experience.