package gitstore

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/model"
)

const (
	MaxCommits              = 10_000
	maxHistoryChanges       = 250_000
	maxHistoryMetadataBytes = 64 << 20
	binaryProbeBytes        = 8_000
)

type blobMetadata struct {
	size   int64
	binary bool
}

// History reads the pinned default-branch tip's first-parent history, root first.
func (r *Repository) History(ctx context.Context) ([]model.Commit, error) {
	var commits []model.Commit
	err := r.RunStream(ctx, nil, func(output io.Reader) error {
		return withMetadataLimit(output, func(limited io.Reader) error {
			var err error
			commits, err = readCommits(limited)
			return err
		})
	}, "log", "--first-parent", "--reverse", "--max-count="+strconv.Itoa(MaxCommits+1),
		"--no-show-signature", "--no-decorate", "--no-notes", "--no-color", "-z",
		"--format=%H%x00%P%x00%an%x00%aI%x00%B", r.DefaultTip(), "--")
	if err != nil {
		return nil, fmt.Errorf("read first-parent commits: %w", err)
	}

	// Supplying each commit's first parent makes diff-tree compare merge
	// commits against that parent and emit one independent delta per commit.
	var diffInput strings.Builder
	for _, commit := range commits {
		diffInput.WriteString(commit.Hash)
		if commit.ParentHash != "" {
			diffInput.WriteByte(' ')
			diffInput.WriteString(commit.ParentHash)
		}
		diffInput.WriteByte('\n')
	}

	blobs := make(map[string]blobMetadata)
	err = r.RunStream(ctx, strings.NewReader(diffInput.String()), func(output io.Reader) error {
		return withMetadataLimit(output, func(limited io.Reader) error {
			return readChanges(limited, commits, blobs)
		})
	}, "diff-tree", "--stdin", "--format=%H", "--always", "--root", "--raw", "-z", "-r",
		"-M", "--no-ext-diff", "--no-textconv", "--no-color", "--ignore-submodules=none")
	if err != nil {
		return nil, fmt.Errorf("read first-parent file changes: %w", err)
	}

	if len(blobs) == 0 {
		return commits, nil
	}

	objectIDs := make([]string, 0, len(blobs))
	for objectID := range blobs {
		objectIDs = append(objectIDs, objectID)
	}
	sort.Strings(objectIDs)
	err = r.RunStream(ctx, strings.NewReader(strings.Join(objectIDs, "\n")+"\n"), func(output io.Reader) error {
		return readBlobs(output, objectIDs, blobs)
	}, "cat-file", "--batch")
	if err != nil {
		return nil, fmt.Errorf("read blob metadata: %w", err)
	}

	for i := range commits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for j := range commits[i].Changes {
			file := &commits[i].Changes[j].File
			if file.Path == "" || file.Mode == "160000" {
				continue
			}
			blob := blobs[file.ObjectID]
			file.Size = blob.size
			file.Binary = blob.binary
			if !file.Binary && file.Mode != "120000" {
				file.Language = model.LanguageForPath(file.Path)
			}
		}
	}
	return commits, nil
}

func withMetadataLimit(output io.Reader, read func(io.Reader) error) error {
	limited := &io.LimitedReader{R: output, N: maxHistoryMetadataBytes + 1}
	if err := read(limited); limited.N == 0 {
		return fmt.Errorf("history metadata exceeds %d bytes", maxHistoryMetadataBytes)
	} else {
		return err
	}
}

func readCommits(output io.Reader) ([]model.Commit, error) {
	reader := bufio.NewReader(output)
	var commits []model.Commit
	for {
		hash, err := readNULField(reader)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(commits) == MaxCommits {
			return nil, fmt.Errorf("first-parent history exceeds %d commits", MaxCommits)
		}
		if !isObjectID(hash) {
			return nil, fmt.Errorf("invalid commit object ID %q", hash)
		}

		var fields [4]string
		for i := range fields {
			fields[i], err = readNULField(reader)
			if err != nil {
				return nil, fmt.Errorf("incomplete metadata for commit %s: %w", hash, err)
			}
		}
		parent, _, _ := strings.Cut(fields[0], " ")
		if len(commits) > 0 && parent != commits[len(commits)-1].Hash {
			return nil, fmt.Errorf("commit %s does not follow its first parent in the history", hash)
		}
		authoredAt, err := time.Parse(time.RFC3339, fields[2])
		if err != nil {
			return nil, fmt.Errorf("parse author date for commit %s: %w", hash, err)
		}
		commits = append(commits, model.Commit{
			Hash:       hash,
			ParentHash: parent,
			Author:     fields[1],
			AuthoredAt: authoredAt,
			Message:    fields[3],
			Changes:    []model.Change{},
		})
	}
	if len(commits) == 0 || commits[0].ParentHash != "" {
		return nil, fmt.Errorf("complete first-parent history with a root commit is required")
	}
	return commits, nil
}

func readChanges(output io.Reader, commits []model.Commit, blobs map[string]blobMetadata) error {
	reader := bufio.NewReader(output)
	commitIndex := -1
	changeCount := 0
	for {
		field, err := readNULField(reader)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		field = strings.TrimPrefix(field, "\n")
		if !strings.HasPrefix(field, ":") {
			commitIndex++
			if commitIndex >= len(commits) || field != commits[commitIndex].Hash {
				return fmt.Errorf("unexpected diff-tree commit ID %q", field)
			}
			continue
		}
		if commitIndex < 0 {
			return fmt.Errorf("diff-tree file change precedes its commit")
		}
		if changeCount == maxHistoryChanges {
			return fmt.Errorf("history exceeds %d file changes", maxHistoryChanges)
		}

		change, err := readChange(field[1:], reader)
		if err != nil {
			return fmt.Errorf("parse change for commit %s: %w", commits[commitIndex].Hash, err)
		}
		commits[commitIndex].Changes = append(commits[commitIndex].Changes, change)
		changeCount++
		if change.File.ObjectID != "" && change.File.Mode != "160000" {
			blobs[change.File.ObjectID] = blobMetadata{}
		}
	}
	if commitIndex != len(commits)-1 {
		return fmt.Errorf("diff-tree ended before all commits were read")
	}
	return nil
}

func readChange(header string, reader *bufio.Reader) (model.Change, error) {
	fields := strings.Fields(header)
	if len(fields) != 5 {
		return model.Change{}, fmt.Errorf("invalid raw diff record %q", header)
	}
	filePath, err := readNULField(reader)
	if err != nil || filePath == "" {
		return model.Change{}, fmt.Errorf("missing file path in raw diff record")
	}
	var change model.Change
	switch fields[4][0] {
	case 'A':
		change.Kind = model.Added
	case 'M', 'T':
		change.Kind = model.Modified
	case 'D':
		return model.Change{Kind: model.Deleted, OldPath: filePath}, nil
	case 'R':
		change.Kind = model.Renamed
		change.OldPath = filePath
		filePath, err = readNULField(reader)
		if err != nil || filePath == "" {
			return model.Change{}, fmt.Errorf("missing destination path in raw rename record")
		}
	default:
		return model.Change{}, fmt.Errorf("unsupported raw diff status %q", fields[4])
	}
	mode, objectID := fields[1], fields[3]
	if !isObjectID(objectID) {
		return model.Change{}, fmt.Errorf("invalid file object ID %q", objectID)
	}
	switch mode {
	case "100644", "100755", "120000", "160000":
	default:
		return model.Change{}, fmt.Errorf("unsupported file mode %q", mode)
	}
	change.File = model.File{Name: path.Base(filePath), Path: filePath, Mode: mode, ObjectID: objectID}
	return change, nil
}

func readBlobs(output io.Reader, ids []string, blobs map[string]blobMetadata) error {
	reader := bufio.NewReader(output)
	var prefix [binaryProbeBytes]byte
	for _, id := range ids {
		header, err := reader.ReadString('\n')
		if err != nil {
			return fmt.Errorf("read header for blob %s: %w", id, err)
		}
		fields := strings.Fields(header)
		if len(fields) != 3 || fields[0] != id || fields[1] != "blob" {
			return fmt.Errorf("unexpected cat-file header for blob %s: %q", id, header)
		}
		size, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || size < 0 {
			return fmt.Errorf("invalid size for blob %s: %q", id, fields[2])
		}
		probeSize := min(size, int64(len(prefix)))
		if _, err := io.ReadFull(reader, prefix[:probeSize]); err != nil {
			return fmt.Errorf("read prefix for blob %s: %w", id, err)
		}
		blobs[id] = blobMetadata{size: size, binary: bytes.IndexByte(prefix[:probeSize], 0) >= 0}
		if _, err := io.CopyN(io.Discard, reader, size-probeSize); err != nil {
			return fmt.Errorf("skip remaining bytes for blob %s: %w", id, err)
		}
		separator, err := reader.ReadByte()
		if err != nil || separator != '\n' {
			return fmt.Errorf("missing end of blob %s in cat-file output", id)
		}
	}
	if _, err := reader.ReadByte(); err != io.EOF {
		return fmt.Errorf("expected end of cat-file output")
	}
	return nil
}

func readNULField(reader *bufio.Reader) (string, error) {
	field, err := reader.ReadString(0)
	if err == io.EOF && field != "" {
		return "", io.ErrUnexpectedEOF
	}
	if err != nil {
		return "", err
	}
	return field[:len(field)-1], nil
}
