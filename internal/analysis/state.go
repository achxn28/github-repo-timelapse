package analysis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/achxn28/github-repo-timelapse/internal/model"
)

// MaxFiles is the maximum number of leaves in a reconstructed state.
const MaxFiles = 10_000

type directory struct {
	path      string
	parent    *directory
	files     map[string]struct{}
	children  map[string]*directory
	size      int64
	fileCount int
}

// State stores the files and directory aggregates for one commit. Construct it
// with NewState before applying deltas.
type State struct {
	files   map[string]model.File
	dirs    map[string]*directory
	changes ChangeCounts
}

func NewState() *State {
	root := &directory{files: make(map[string]struct{}), children: make(map[string]*directory)}
	return &State{
		files: make(map[string]model.File),
		dirs:  map[string]*directory{"": root},
	}
}

// Apply applies one commit delta atomically. Removals precede writes to allow
// rename chains and file-to-directory replacements.
func (s *State) Apply(ctx context.Context, commit model.Commit) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	removals := make(map[string]struct{})
	writes := make(map[string]model.ChangeKind)
	var renamedIDs map[string]string
	for _, change := range commit.Changes {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch change.Kind {
		case model.Added, model.Modified, model.Deleted, model.Renamed:
		default:
			return fmt.Errorf("unknown change type %q", change.Kind)
		}
		if change.Kind == model.Deleted || change.Kind == model.Renamed {
			source, exists := s.files[change.OldPath]
			if !exists {
				return fmt.Errorf("cannot remove missing file %q", change.OldPath)
			}
			if _, duplicate := removals[change.OldPath]; duplicate {
				return fmt.Errorf("duplicate removal of %q", change.OldPath)
			}
			removals[change.OldPath] = struct{}{}
			if change.Kind == model.Renamed {
				if renamedIDs == nil {
					renamedIDs = make(map[string]string)
				}
				renamedIDs[change.OldPath] = source.ID
			}
		}
		if change.Kind != model.Deleted {
			file := change.File
			if file.Path == "" || file.Path == "." || file.Path == ".." ||
				strings.HasPrefix(file.Path, "/") || strings.HasPrefix(file.Path, "../") ||
				strings.ContainsRune(file.Path, 0) || path.Clean(file.Path) != file.Path || file.Size < 0 {
				return fmt.Errorf("invalid file metadata for %q", file.Path)
			}
			if _, duplicate := writes[file.Path]; duplicate {
				return fmt.Errorf("duplicate write to %q", file.Path)
			}
			writes[file.Path] = change.Kind
		}
	}

	removedByDirectory := make(map[string]int)
	for filePath := range removals {
		for dirPath := parentPath(filePath); dirPath != ""; dirPath = parentPath(dirPath) {
			removedByDirectory[dirPath]++
		}
	}
	fileCount := len(s.files) - len(removals)
	for filePath, kind := range writes {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, exists := s.files[filePath]
		_, removed := removals[filePath]
		willExist := exists && !removed
		if willExist != (kind == model.Modified) {
			return fmt.Errorf("cannot %s file %q in current state", kind, filePath)
		}
		if kind == model.Modified {
			continue
		}
		fileCount++
		if dir := s.dirs[filePath]; dir != nil && dir.fileCount > removedByDirectory[filePath] {
			return fmt.Errorf("file %q conflicts with a directory", filePath)
		}
		for dirPath := parentPath(filePath); dirPath != ""; dirPath = parentPath(dirPath) {
			_, isFile := s.files[dirPath]
			_, removed := removals[dirPath]
			_, written := writes[dirPath]
			if isFile && !removed || written {
				return fmt.Errorf("directory %q conflicts with a file", dirPath)
			}
		}
	}
	if fileCount > MaxFiles {
		return fmt.Errorf("state exceeds the limit of %d files", MaxFiles)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	for filePath := range removals {
		s.remove(filePath)
	}
	s.changes = ChangeCounts{}
	for _, change := range commit.Changes {
		file := change.File
		file.UpdatedIn, file.LastChange = commit.Hash, change.Kind
		switch change.Kind {
		case model.Added:
			hash := sha256.Sum256([]byte(commit.Hash + "\x00" + file.Path))
			file.ID = hex.EncodeToString(hash[:])
			s.write(file, true)
			s.changes.Added++
		case model.Renamed:
			file.ID = renamedIDs[change.OldPath]
			s.write(file, true)
			s.changes.Renamed++
		case model.Modified:
			file.ID = s.files[file.Path].ID
			s.write(file, false)
			s.changes.Modified++
		case model.Deleted:
			s.changes.Deleted++
		}
	}
	return nil
}

func parentPath(filePath string) string {
	index := strings.LastIndexByte(filePath, '/')
	if index < 0 {
		return ""
	}
	return filePath[:index]
}

func (s *State) ensureDirectory(dirPath string) *directory {
	if dir := s.dirs[dirPath]; dir != nil {
		return dir
	}
	parent := s.ensureDirectory(parentPath(dirPath))
	dir := &directory{
		path: dirPath, parent: parent,
		files: make(map[string]struct{}), children: make(map[string]*directory),
	}
	parent.children[dirPath] = dir
	s.dirs[dirPath] = dir
	return dir
}

func (s *State) write(file model.File, added bool) {
	file.Name = path.Base(file.Path)
	dir := s.ensureDirectory(parentPath(file.Path))
	delta := file.Size - s.files[file.Path].Size
	s.files[file.Path] = file
	dir.files[file.Path] = struct{}{}
	for ; dir != nil; dir = dir.parent {
		dir.size += delta
		if added {
			dir.fileCount++
		}
	}
}

func (s *State) remove(filePath string) {
	file := s.files[filePath]
	dir := s.dirs[parentPath(filePath)]
	delete(s.files, filePath)
	delete(dir.files, filePath)
	for ; dir != nil; dir = dir.parent {
		dir.size -= file.Size
		dir.fileCount--
		if dir.fileCount == 0 && dir.parent != nil {
			delete(dir.parent.children, dir.path)
			delete(s.dirs, dir.path)
		}
	}
}

// Files returns a copy of the repository-relative file map.
func (s *State) Files() map[string]model.File {
	return maps.Clone(s.files)
}

func (s *State) FileCount() int {
	return len(s.files)
}

// Tree returns a detached directory tree with children ordered by path.
func (s *State) Tree() model.Directory {
	return s.tree(s.dirs[""])
}

func (s *State) tree(dir *directory) model.Directory {
	tree := model.Directory{Name: path.Base(dir.path), Path: dir.path, Size: dir.size}
	for _, filePath := range slices.Sorted(maps.Keys(dir.files)) {
		tree.Files = append(tree.Files, s.files[filePath])
	}
	for _, dirPath := range slices.Sorted(maps.Keys(dir.children)) {
		tree.Directories = append(tree.Directories, s.tree(dir.children[dirPath]))
	}
	return tree
}
