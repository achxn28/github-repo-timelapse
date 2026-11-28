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
	ID         string     `json:"id,omitempty"`
	UpdatedIn  string     `json:"updatedIn,omitempty"`
	LastChange ChangeKind `json:"lastChange,omitempty"`
	Name       string     `json:"name"`
	Path       string     `json:"path"`
	ObjectID   string     `json:"objectId"`
	Mode       string     `json:"mode"`
	Size       int64      `json:"size"`
	Language   string     `json:"language,omitempty"`
	Binary     bool       `json:"binary"`
}

// Change records a removal by OldPath and a write by File. A rename has both.
type Change struct {
	Kind    ChangeKind `json:"kind"`
	OldPath string     `json:"oldPath,omitempty"`
	File    File       `json:"file,omitzero"`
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
	Name        string      `json:"name"`
	Path        string      `json:"path"`
	Size        int64       `json:"size"`
	Files       []File      `json:"files,omitempty"`
	Directories []Directory `json:"directories,omitempty"`
}
