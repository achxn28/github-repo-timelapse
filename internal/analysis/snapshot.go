package analysis

import (
	"maps"
	"slices"
)

const DefaultSnapshotInterval = 50

// Bound the file and directory entries retained across one prepared history.
const maxSnapshotEntries = 80_000

type snapshot struct {
	index int
	state *State
}

type snapshotBuilder struct {
	interval int
	limit    int
	entries  int
	items    []snapshot
}

func (b *snapshotBuilder) record(index int, state *State) {
	count := index + 1
	if b.interval == 0 || count%b.interval != 0 {
		return
	}
	size := state.entryCount()
	// A single state may be too large for the whole budget. Keep the existing
	// snapshots available and try again at the next interval.
	if size > b.limit {
		return
	}
	for b.entries+size > b.limit {
		// Keep every second snapshot to spread checkpoints across the history.
		b.interval *= 2
		b.items = slices.DeleteFunc(b.items, func(entry snapshot) bool {
			if (entry.index+1)%b.interval == 0 {
				return false
			}
			b.entries -= entry.state.entryCount()
			return true
		})
		if count%b.interval != 0 {
			return
		}
	}
	b.items = append(b.items, snapshot{index: index, state: state.clone()})
	b.entries += size
}

func (s *State) entryCount() int {
	return len(s.files) + len(s.dirs)
}

// clone shares immutable strings and copies every mutable map and node.
func (s *State) clone() *State {
	clonedState := &State{
		files:   maps.Clone(s.files),
		dirs:    make(map[string]*directory, len(s.dirs)),
		changes: s.changes,
	}
	for path, dir := range s.dirs {
		clonedState.dirs[path] = &directory{
			path: path, files: maps.Clone(dir.files), children: make(map[string]*directory, len(dir.children)),
			size: dir.size, fileCount: dir.fileCount,
		}
	}
	for path, dir := range s.dirs {
		if dir.parent != nil {
			cloned := clonedState.dirs[path]
			cloned.parent = clonedState.dirs[dir.parent.path]
			cloned.parent.children[path] = cloned
		}
	}
	return clonedState
}
