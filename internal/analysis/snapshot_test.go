package analysis

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"testing"

	"github.com/achxn28/github-repo-timelapse/internal/model"
)

func TestSnapshotSeekIsIndependent(t *testing.T) {
	ctx := t.Context()
	history := &History{commits: []model.Commit{
		{Hash: "initial", Changes: []model.Change{
			{Kind: model.Added, File: model.File{Path: "src/old.go", Language: "Go", Size: 20}},
		}},
		{Hash: "rename", Changes: []model.Change{
			{Kind: model.Renamed, OldPath: "src/old.go", File: model.File{Path: "lib/new.go", Language: "Go", Size: 22}},
		}},
		{Hash: "delete", Changes: []model.Change{{Kind: model.Deleted, OldPath: "lib/new.go"}}},
	}}
	prepared, stats, err := history.Prepare(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(history.snapshots) != 0 || len(prepared.snapshots) != 1 || prepared.snapshots[0].index != 1 {
		t.Fatalf("invalid snapshots: %+v", prepared.snapshots)
	}
	wantStats, err := history.Statistics(ctx)
	if err != nil || !reflect.DeepEqual(stats, wantStats) {
		t.Fatalf("snapshot preparation changed history statistics: %+v, %v", stats, err)
	}
	exact, err := prepared.StateAt(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := history.StateAt(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := exact.Apply(ctx, history.commits[2]); err != nil {
		t.Fatal(err)
	}
	if got := exact.Tree(); got.Size != 0 || len(got.Directories) != 0 {
		t.Fatalf("deleted directory remains in returned state: %+v", got)
	}
	again, err := prepared.StateAt(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.Tree(), baseline.Tree()) ||
		!reflect.DeepEqual(again.Statistics(), baseline.Statistics()) {
		t.Fatal("mutating one seek changed the checkpoint")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := prepared.StateAt(canceled, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled snapshot seek returned %v", err)
	}
	if _, _, err := history.Prepare(canceled, 2); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled preparation returned %v", err)
	}
}

func TestSnapshotBudgetSpreadsRemainingCheckpoints(t *testing.T) {
	state := NewState()
	err := state.Apply(t.Context(), model.Commit{Changes: []model.Change{
		{Kind: model.Added, File: model.File{Path: "dir/a", Size: 1}},
		{Kind: model.Added, File: model.File{Path: "dir/b", Size: 2}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	builder := snapshotBuilder{interval: 1, limit: 2 * state.entryCount()}
	for index := range 8 {
		builder.record(index, state)
		if builder.entries > builder.limit {
			t.Fatalf("checkpoint %d exceeded the retained entry budget", index)
		}
	}
	if len(builder.items) != 2 || builder.items[0].index != 3 || builder.items[1].index != 7 {
		t.Fatalf("expected evenly spaced remaining checkpoints, got %+v", builder.items)
	}
}

func BenchmarkSnapshots(b *testing.B) {
	const commitCount = 1_000
	const fileCount = 5_000
	const ramp = 100
	const edits = 16
	history := &History{commits: make([]model.Commit, commitCount)}
	files := make([]model.File, fileCount)
	for i := range files {
		files[i] = model.File{
			Path: fmt.Sprintf("src/group%d/file%d.go", i%50, i),
			Size: 1024, Language: "Go",
		}
	}
	for index := range history.commits {
		commit := model.Commit{Hash: strconv.Itoa(index)}
		if index < ramp {
			start := index * fileCount / ramp
			for _, file := range files[start : start+fileCount/ramp] {
				commit.Changes = append(commit.Changes, model.Change{Kind: model.Added, File: file})
			}
		} else {
			for offset := range edits {
				file := files[(index*edits+offset)%fileCount]
				file.Size += int64(index)
				commit.Changes = append(commit.Changes, model.Change{Kind: model.Modified, File: file})
			}
		}
		history.commits[index] = commit
	}
	for _, interval := range []int{0, DefaultSnapshotInterval} {
		b.Run(fmt.Sprintf("interval=%d", interval), func(b *testing.B) {
			b.Run("prepare", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, _, err := history.Prepare(b.Context(), interval); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("seek", func(b *testing.B) {
				prepared, _, err := history.Prepare(b.Context(), interval)
				if err != nil {
					b.Fatal(err)
				}
				var entries int
				for _, snapshot := range prepared.snapshots {
					entries += snapshot.state.entryCount()
				}
				b.ReportAllocs()
				index := 0
				for b.Loop() {
					if _, err := prepared.StateAt(b.Context(), index); err != nil {
						b.Fatal(err)
					}
					index = (index + 347) % commitCount
				}
				b.ReportMetric(float64(len(prepared.snapshots)), "snapshots")
				b.ReportMetric(float64(entries), "retained_entries")
			})
		})
	}
}
