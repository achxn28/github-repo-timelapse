package analysis_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/analysis"
	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
	"github.com/achxn28/github-repo-timelapse/internal/model"
)

const unusualPath = "odd/-name\tline\nλ.go"

type fixture struct {
	tb       testing.TB
	gitPath  string
	root     string
	worktree string
	bare     string
}

func newFixture(tb testing.TB, initOptions ...string) fixture {
	tb.Helper()
	gitPath, err := exec.LookPath("git")
	if err != nil {
		tb.Skip("Git CLI is required for the repository fixture")
	}
	root := tb.TempDir()
	f := fixture{
		tb:       tb,
		gitPath:  gitPath,
		root:     root,
		worktree: filepath.Join(root, "work"),
		bare:     filepath.Join(root, "fixture.git"),
	}
	initArgs := []string{"init", "--quiet", "--initial-branch=trunk", "--template="}
	initArgs = append(initArgs, initOptions...)
	f.git(root, append(initArgs, f.worktree)...)
	return f
}

func (f fixture) git(dir string, args ...string) []byte {
	f.tb.Helper()
	return f.gitAt(dir, "2001-06-10T12:00:00Z", args...)
}

func (f fixture) gitAt(dir, date string, args ...string) []byte {
	f.tb.Helper()
	gitArgs := append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null"}, args...)
	cmd := exec.CommandContext(f.tb.Context(), f.gitPath, gitArgs...)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + f.root,
		"LC_ALL=C",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=Fixture Author",
		"GIT_AUTHOR_EMAIL=author@example.test",
		"GIT_COMMITTER_NAME=Fixture Committer",
		"GIT_COMMITTER_EMAIL=committer@example.test",
		"GIT_AUTHOR_DATE=" + date,
		"GIT_COMMITTER_DATE=" + date,
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		f.tb.Fatalf("git %q: %v\n%s", args, err, output)
	}
	return output
}

func (f fixture) write(name, content string) {
	f.tb.Helper()
	destination := filepath.Join(f.worktree, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		f.tb.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte(content), 0o644); err != nil {
		f.tb.Fatal(err)
	}
}

func (f fixture) remove(name string) {
	f.tb.Helper()
	if err := os.RemoveAll(filepath.Join(f.worktree, filepath.FromSlash(name))); err != nil {
		f.tb.Fatal(err)
	}
}

func (f fixture) symlink(name, target string) {
	f.tb.Helper()
	if err := os.Symlink(target, filepath.Join(f.worktree, name)); err != nil {
		f.tb.Fatal(err)
	}
}

func (f fixture) commit(date string, message ...string) string {
	f.tb.Helper()
	args := []string{"commit", "--quiet", "--allow-empty"}
	for _, paragraph := range message {
		args = append(args, "-m", paragraph)
	}
	f.gitAt(f.worktree, date, args...)
	return strings.TrimSpace(string(f.git(f.worktree, "rev-parse", "HEAD")))
}

func (f fixture) open() *gitstore.Repository {
	f.tb.Helper()
	f.git(f.root, "clone", "--quiet", "--bare", "--template=", "--", f.worktree, f.bare)
	repo, err := gitstore.Open(f.tb.Context(), f.bare)
	if err != nil {
		f.tb.Fatal(err)
	}
	f.tb.Cleanup(func() {
		if err := repo.Close(); err != nil {
			f.tb.Error(err)
		}
	})
	return repo
}

func TestRepositoryHistoryMatchesGit(t *testing.T) {
	const (
		rootDate   = "2001-06-10T12:00:00Z"
		changeDate = "2001-06-08T12:00:00Z"
	)
	f := newFixture(t)
	f.write("src/rename-me.go", "package fixture\n\nfunc preserve() int { return 42 }\n")
	f.write("src/keep.go", "package fixture\n")
	f.write("nest/old/deep/only.txt", "delete me\n")
	f.write("reverse/deep/only.md", "directory becomes a file\n")
	f.write("switch", "file becomes a directory\n")
	f.write("ordinary.txt", "ordinary text\n")
	f.write("empty", "")
	f.write(unusualPath, "package fixture\n")
	f.write("asset.go", "package fixture\x00\xff\n")
	f.symlink("symbolic.go", "../outside")
	f.git(f.worktree, "add", "--all")
	initial := f.commit(rootDate, "Initial source", "Second paragraph.")

	f.write("lib/copied.txt", "package fixture\n")
	f.git(f.worktree, "mv", "--", "src/rename-me.go", "lib/moved.go")
	f.remove("nest/old/deep/only.txt")
	f.remove("switch")
	f.write("switch/deep/new.go", "package moved\n")
	f.remove("reverse")
	f.write("reverse", "a regular file again\n")
	f.remove("ordinary.txt")
	f.symlink("ordinary.txt", "empty")
	f.write("src/keep.go", "package fixture\n\nconst Keep = true\n")
	f.git(f.worktree, "add", "--all")
	changed := f.commit(changeDate, "Rename and replace paths")

	f.git(f.worktree, "checkout", "--quiet", "-b", "side")
	f.write("side/transient.go", "package transient\n")
	f.git(f.worktree, "add", "--all")
	sideOne := f.commit("2001-06-11T12:00:00Z", "Add transient side file")
	f.remove("side/transient.go")
	f.write("side/merged.go", "package merged\n")
	f.git(f.worktree, "add", "--all")
	sideTwo := f.commit("2001-06-12T12:00:00Z", "Replace transient side file")

	f.git(f.worktree, "checkout", "--quiet", "trunk")
	f.write("main.md", "# Main branch\n")
	f.git(f.worktree, "add", "--all")
	f.git(f.worktree, "update-index", "--add", "--cacheinfo", "160000,"+initial+",modules/linked")
	main := f.commit("2001-06-13T12:00:00Z", "Add a regular file and gitlink")
	f.gitAt(f.worktree, "2001-06-09T12:00:00Z", "merge", "--quiet", "--no-ff", "-m", "Merge side", "side")
	merge := strings.TrimSpace(string(f.git(f.worktree, "rev-parse", "HEAD")))

	f.git(f.worktree, "read-tree", "--empty")
	removed := f.commit("2001-06-14T12:00:00Z", "Remove all files")
	empty := f.commit("2001-06-15T12:00:00Z", "Empty commit")
	repo := f.open()

	if branch := repo.DefaultBranch(); branch != "trunk" {
		t.Fatalf("default branch = %q, want trunk", branch)
	}
	history, err := analysis.FromRepository(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	commits := history.Commits()
	expectedOrder := []string{initial, changed, main, merge, removed, empty}
	if len(commits) != len(expectedOrder) {
		t.Fatalf("got %d commits, want %d along the default branch's first parents", len(commits), len(expectedOrder))
	}
	parent := ""
	for index, commit := range commits {
		if commit.Hash != expectedOrder[index] || commit.ParentHash != parent {
			t.Errorf("commit %d = (%s, %s), want (%s, %s)", index, commit.Hash, commit.ParentHash, expectedOrder[index], parent)
		}
		if commit.Hash == sideOne || commit.Hash == sideTwo {
			t.Errorf("side commit %s appeared in first-parent history", commit.Hash)
		}
		parent = commit.Hash
	}
	if commits[0].Author != "Fixture Author" || strings.TrimRight(commits[0].Message, "\n") != "Initial source\n\nSecond paragraph." {
		t.Errorf("unexpected initial author or message: %q, %q", commits[0].Author, commits[0].Message)
	}
	if want, _ := time.Parse(time.RFC3339, changeDate); !commits[1].AuthoredAt.Equal(want) || !commits[1].AuthoredAt.Before(commits[0].AuthoredAt) {
		t.Errorf("second commit author time = %v, want %v (before first commit)", commits[1].AuthoredAt, want)
	}

	assertChange(t, commits[0], model.Added, "", unusualPath)
	assertChange(t, commits[1], model.Renamed, "src/rename-me.go", "lib/moved.go")
	assertChange(t, commits[1], model.Modified, "", "src/keep.go")
	assertChange(t, commits[1], model.Modified, "", "ordinary.txt")
	assertChange(t, commits[1], model.Deleted, "nest/old/deep/only.txt", "")
	assertChange(t, commits[1], model.Added, "", "switch/deep/new.go")
	if len(commits[3].Changes) != 1 {
		t.Errorf("merge has %d changes, want one change relative to first parent", len(commits[3].Changes))
	}
	assertChange(t, commits[3], model.Added, "", "side/merged.go")
	if len(commits[5].Changes) != 0 {
		t.Errorf("empty commit records changes: %+v", commits[5].Changes)
	}

	sequential := analysis.NewState()
	fileStates := make([]map[string]model.File, len(commits))
	treeStates := make([]model.Directory, len(commits))
	for index, commit := range commits {
		if err := sequential.Apply(t.Context(), commit); err != nil {
			t.Fatalf("apply commit %d: %v", index, err)
		}
		fileStates[index] = sequential.Files()
		treeStates[index] = sequential.Tree()
		assertNativeTree(t, f, commit.Hash, fileStates[index], treeStates[index])
	}
	for _, index := range []int{4, 1, 5, 0, 3, 2, 1} {
		state, err := history.StateAt(t.Context(), index)
		if err != nil {
			t.Fatalf("seek to commit %d: %v", index, err)
		}
		if !reflect.DeepEqual(state.Files(), fileStates[index]) || !reflect.DeepEqual(state.Tree(), treeStates[index]) {
			t.Errorf("seek to commit %d disagrees with sequential replay", index)
		}
	}
	prepared, _, err := history.Prepare(t.Context(), 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []int{4, 1, 5, 0, 3, 2, 1} {
		state, err := prepared.StateAt(t.Context(), index)
		if err != nil {
			t.Fatalf("snapshot seek to commit %d: %v", index, err)
		}
		if !reflect.DeepEqual(state.Files(), fileStates[index]) || !reflect.DeepEqual(state.Tree(), treeStates[index]) {
			t.Errorf("snapshot seek to commit %d disagrees with sequential replay and Git", index)
		}
	}
	binary := fileStates[0]["asset.go"]
	if !binary.Binary || binary.Language != "" || binary.Size == 0 {
		t.Errorf("binary file with a Go extension should have size and no language: %+v", binary)
	}
	if source := fileStates[0][unusualPath]; source.Binary || source.Language != "Go" {
		t.Errorf("unexpected Go file classification: %+v", source)
	}
	if symbolic := fileStates[0]["symbolic.go"]; symbolic.Language != "" || symbolic.Size != int64(len("../outside")) {
		t.Errorf("symbolic link should retain link payload size and have no language: %+v", symbolic)
	}
	if link := fileStates[2]["modules/linked"]; link.Language != "" || link.Size != 0 {
		t.Errorf("gitlink should retain metadata without assigning source or blob size: %+v", link)
	}
	for _, index := range []int{-1, len(commits)} {
		if _, err := history.StateAt(t.Context(), index); err == nil {
			t.Errorf("seek to invalid commit %d succeeded", index)
		}
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := history.StateAt(canceled, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled seek error = %v, want context.Canceled", err)
	}
	if _, err := analysis.FromRepository(canceled, repo); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled analysis error = %v, want context.Canceled", err)
	}
	for _, worktreePath := range []string{"src", "modules", "symbolic.go"} {
		if _, err := os.Lstat(filepath.Join(f.bare, worktreePath)); !os.IsNotExist(err) {
			t.Errorf("analysis materialized a worktree path %q: %v", worktreePath, err)
		}
	}
}

func TestSHA256RepositoryMatchesGit(t *testing.T) {
	help, _ := exec.CommandContext(t.Context(), "git", "init", "-h").CombinedOutput()
	if !bytes.Contains(help, []byte("--object-format")) {
		t.Skip("Git init does not support choosing a SHA-256 object format")
	}
	f := newFixture(t, "--object-format=sha256")
	f.write("src/main.go", "package fixture\n")
	f.git(f.worktree, "add", "--all")
	f.git(f.worktree, "update-index", "--chmod=+x", "src/main.go")
	hash := f.commit("2001-06-10T12:00:00Z", "Add an executable blob")
	repo := f.open()
	history, err := analysis.FromRepository(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	commits := history.Commits()
	if len(commits) != 1 || commits[0].Hash != hash || len(hash) != 64 {
		t.Fatalf("unexpected SHA-256 commit history: %+v", commits)
	}
	state, err := history.StateAt(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	files := state.Files()
	if file := files["src/main.go"]; len(file.ObjectID) != 64 || file.Mode != "100755" {
		t.Errorf("unexpected executable blob: %+v", file)
	}
	assertNativeTree(t, f, hash, files, state.Tree())
}

func assertChange(t *testing.T, commit model.Commit, kind model.ChangeKind, oldPath, newPath string) {
	t.Helper()
	for _, change := range commit.Changes {
		if change.Kind == kind && change.OldPath == oldPath && change.File.Path == newPath {
			return
		}
	}
	t.Errorf("commit %s has no %s change from %q to %q: %+v", commit.Hash, kind, oldPath, newPath, commit.Changes)
}

func assertNativeTree(t *testing.T, f fixture, hash string, files map[string]model.File, tree model.Directory) {
	t.Helper()
	wantSizes := map[string]int64{"": 0}
	wantFiles := make(map[string]bool)
	for _, record := range bytes.Split(f.git(f.bare, "ls-tree", "-r", "-t", "-l", "-z", hash), []byte{0}) {
		if len(record) == 0 {
			continue
		}
		header, nameBytes, found := bytes.Cut(record, []byte{'\t'})
		fields := strings.Fields(string(header))
		if !found || len(fields) != 4 {
			t.Fatalf("invalid ls-tree record: %q", record)
		}
		mode, kind, object := fields[0], fields[1], fields[2]
		name := string(nameBytes)
		if kind == "tree" {
			if _, exists := wantSizes[name]; !exists {
				wantSizes[name] = 0
			}
			continue
		}

		var size int64
		if kind == "blob" {
			var err error
			size, err = strconv.ParseInt(fields[3], 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			objectSize := strings.TrimSpace(string(f.git(f.bare, "cat-file", "-s", object)))
			if objectSize != fields[3] {
				t.Fatalf("cat-file and ls-tree disagree about %q at %s: %s vs %d", name, hash, objectSize, size)
			}
		}
		wantFiles[name] = true
		got, ok := files[name]
		if !ok || got.Name != path.Base(name) || got.Path != name || got.Mode != mode || got.ObjectID != object || got.Size != size {
			t.Errorf("%s: file %q = %+v, want mode %s, object %s, size %d", hash, name, got, mode, object, size)
		}
		wantSizes[""] += size
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			wantSizes[dir] += size
		}
	}
	if len(files) != len(wantFiles) {
		t.Errorf("%s: got %d files, want %d", hash, len(files), len(wantFiles))
	}
	if tree.Name != "." || tree.Path != "" {
		t.Errorf("%s: incorrect root name %q or path %q", hash, tree.Name, tree.Path)
	}

	seenDirs := make(map[string]bool)
	seenFiles := make(map[string]bool)
	var visit func(model.Directory)
	visit = func(dir model.Directory) {
		want, ok := wantSizes[dir.Path]
		if !ok || seenDirs[dir.Path] || dir.Size != want {
			t.Errorf("%s: directory %q has size %d, expected %d (exists=%t, duplicate=%t)",
				hash, dir.Path, dir.Size, want, ok, seenDirs[dir.Path])
		}
		seenDirs[dir.Path] = true
		for _, file := range dir.Files {
			if !wantFiles[file.Path] || seenFiles[file.Path] || parentPath(file.Path) != dir.Path || file != files[file.Path] {
				t.Errorf("%s: unexpected file %+v in directory %q", hash, file, dir.Path)
			}
			seenFiles[file.Path] = true
		}
		for _, child := range dir.Directories {
			if child.Name != path.Base(child.Path) || parentPath(child.Path) != dir.Path || seenDirs[child.Path] {
				t.Errorf("%s: incorrect child directory %q in %q", hash, child.Path, dir.Path)
				continue
			}
			visit(child)
		}
	}
	visit(tree)
	if len(seenFiles) != len(wantFiles) || len(seenDirs) != len(wantSizes) {
		t.Errorf("%s: tree has %d files and %d directories (including root), want %d files and %d directories",
			hash, len(seenFiles), len(seenDirs), len(wantFiles), len(wantSizes))
	}
}

func parentPath(name string) string {
	if parent := path.Dir(name); parent != "." {
		return parent
	}
	return ""
}

func BenchmarkPhase1(b *testing.B) {
	for _, size := range []struct {
		name    string
		files   int
		commits int
	}{
		{name: "small", files: 32, commits: 8},
		{name: "medium", files: 512, commits: 96},
	} {
		b.Run(size.name, func(b *testing.B) {
			f := newFixture(b)
			fileName := func(index int) string {
				return fmt.Sprintf("dir%d/file%d.go", index%16, index)
			}
			for index := range size.files {
				f.write(fileName(index), fmt.Sprintf("package fixture\n\nconst File%d = %d\n", index, index))
			}
			f.git(f.worktree, "add", "--all")
			f.commit("2001-06-10T12:00:00Z", "Add synthetic source files")
			for index := 1; index < size.commits; index++ {
				name := fileName(index % size.files)
				f.write(name, fmt.Sprintf("package fixture\n\nconst Modified = %d\n", index))
				f.git(f.worktree, "add", "--", name)
				f.commit("2001-06-10T12:00:00Z", fmt.Sprintf("Modify file in commit %d", index))
			}
			repo := f.open()
			b.Run("extract", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := repo.History(b.Context()); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("analyze", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					history, err := analysis.FromRepository(b.Context(), repo)
					if err != nil {
						b.Fatal(err)
					}
					if _, err := history.StateAt(b.Context(), size.commits-1); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("seek", func(b *testing.B) {
				history, err := analysis.FromRepository(b.Context(), repo)
				if err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				index := 0
				for b.Loop() {
					if _, err := history.StateAt(b.Context(), index); err != nil {
						b.Fatal(err)
					}
					index = (index + 37) % size.commits
				}
			})
		})
	}
}
