// Package storage persists completed analyses in SQLite.
package storage

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/model"
	_ "modernc.org/sqlite"
)

const (
	schemaVersion = 1
	maxPayload    = 128 << 20
	maxDecoded    = 256 << 20
	maxTotal      = 256 << 20
)

// Record describes the most recent successfully analyzed default-branch tip.
type Record struct {
	Branch    string
	Tip       string
	CheckedAt time.Time
	payload   []byte
}

type Summary struct {
	Repository string    `json:"repository"`
	Branch     string    `json:"branch"`
	Tip        string    `json:"tip"`
	CheckedAt  time.Time `json:"checkedAt"`
}

type Store struct {
	db *sql.DB
}

func Open(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(abs, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}

	uriPath := filepath.ToSlash(abs)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: uriPath,
		RawQuery: "_pragma=busy_timeout%285000%29"}).String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS analyses (
		repository TEXT PRIMARY KEY,
		branch TEXT NOT NULL,
		tip TEXT NOT NULL,
		checked_at INTEGER NOT NULL,
		schema_version INTEGER NOT NULL,
		payload BLOB NOT NULL
	)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// Recent returns metadata for the most recently checked compatible analyses.
func (s *Store) Recent(ctx context.Context, limit int) ([]Summary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT repository, branch, tip, checked_at FROM analyses
		WHERE schema_version = ? ORDER BY checked_at DESC, repository LIMIT ?`,
		schemaVersion, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Summary{}
	for rows.Next() {
		var item Summary
		var checkedAt int64
		if err := rows.Scan(&item.Repository, &item.Branch, &item.Tip, &checkedAt); err != nil {
			return nil, err
		}
		item.CheckedAt = time.UnixMilli(checkedAt).UTC()
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) Latest(ctx context.Context, repository string) (Record, bool, error) {
	var record Record
	var checkedAt int64
	err := s.db.QueryRowContext(ctx, `SELECT branch, tip, checked_at, payload FROM analyses
		WHERE repository = ? AND schema_version = ?`, repository, schemaVersion).
		Scan(&record.Branch, &record.Tip, &checkedAt, &record.payload)
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	record.CheckedAt = time.UnixMilli(checkedAt).UTC()
	return record, true, nil
}

func (r Record) Commits() ([]model.Commit, error) {
	if len(r.payload) > maxPayload {
		return nil, errors.New("saved analysis exceeds the payload limit")
	}
	zip, err := gzip.NewReader(bytes.NewReader(r.payload))
	if err != nil {
		return nil, err
	}
	defer zip.Close()
	limited := &io.LimitedReader{R: zip, N: maxDecoded + 1}
	var commits []model.Commit
	decoder := gob.NewDecoder(limited)
	if err := decoder.Decode(&commits); err != nil {
		return nil, err
	}
	// Read through the gzip footer to verify the checksum.
	if _, err := io.Copy(io.Discard, limited); err != nil {
		return nil, err
	}
	if limited.N == 0 {
		return nil, errors.New("saved analysis exceeds the decoded size limit")
	}
	if len(commits) == 0 || commits[len(commits)-1].Hash != r.Tip {
		return nil, errors.New("saved history does not match its recorded tip")
	}
	return commits, nil
}

// Save atomically replaces the completed result and prunes older saved entries.
func (s *Store) Save(ctx context.Context, repository string, record Record, commits []model.Commit) error {
	var payload bytes.Buffer
	zip, err := gzip.NewWriterLevel(&payload, gzip.BestSpeed)
	if err != nil {
		return err
	}
	if err := gob.NewEncoder(zip).Encode(commits); err != nil {
		return err
	}
	if err := zip.Close(); err != nil {
		return err
	}
	if payload.Len() > maxPayload {
		return fmt.Errorf("compressed analysis exceeds %d bytes", maxPayload)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	written, err := tx.ExecContext(ctx, `INSERT INTO analyses
		(repository, branch, tip, checked_at, schema_version, payload)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(repository) DO UPDATE SET branch = excluded.branch, tip = excluded.tip,
			checked_at = excluded.checked_at, schema_version = excluded.schema_version,
			payload = excluded.payload
		WHERE analyses.schema_version < excluded.schema_version OR
			(analyses.schema_version = excluded.schema_version AND analyses.checked_at <= excluded.checked_at)`,
		repository, record.Branch, record.Tip, record.CheckedAt.UnixMilli(), schemaVersion, payload.Bytes())
	if err != nil {
		return err
	}
	count, err := written.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("a newer analysis was already saved")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM analyses WHERE repository IN (
		SELECT repository FROM (
			SELECT repository, sum(length(payload)) OVER (
				ORDER BY (repository = ?) DESC, checked_at DESC, repository
				ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
			) AS total_bytes FROM analyses
		) WHERE total_bytes > ?
	)`, repository, maxTotal); err != nil {
		return err
	}
	return tx.Commit()
}

// MarkChecked updates metadata only if the saved branch and tip still match.
func (s *Store) MarkChecked(ctx context.Context, repository string, record Record) error {
	changed, err := s.db.ExecContext(ctx, `UPDATE analyses SET checked_at = max(checked_at, ?)
		WHERE repository = ? AND branch = ? AND tip = ? AND schema_version = ?`,
		record.CheckedAt.UnixMilli(), repository, record.Branch, record.Tip, schemaVersion)
	if err != nil {
		return err
	}
	count, err := changed.RowsAffected()
	if err == nil && count != 1 {
		return errors.New("saved analysis changed while checking GitHub")
	}
	return err
}
