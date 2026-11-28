// Package model defines the Git metadata shared by extraction and reconstruction.
package model

import "time"

type ChangeKind string

const (
	Added    ChangeKind = "added"
	Modified ChangeKind = "modified"
	Deleted  ChangeKind = "deleted"
	Renamed  ChangeKind = "renamed"
)

// File describes a leaf of a Git tree. Mode distinguishes regular files,
// symbolic links, and submodule references.
type File struct {
	Name     string
	Path     string
	ObjectID string
	Mode     string
	Size     int64
	Language string
	Binary   bool
}

// Change records a removal by OldPath and a write by File. A rename has both.
type Change struct {
	Kind    ChangeKind
	OldPath string
	File    File
}

// Commit contains the delta from its first parent, or from an empty tree.
type Commit struct {
	Hash       string
	ParentHash string
	Author     string
	AuthoredAt time.Time
	Message    string
	Changes    []Change
}

// Directory groups child directories and file leaves. Size includes all
// descendants. The repository root has name "." and an empty Path.
type Directory struct {
	Name        string
	Path        string
	Size        int64
	Files       []File
	Directories []Directory
}
