package analysis

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/achxn28/github-repo-timelapse/internal/model"
)

func TestApplyPreservesStateOnError(t *testing.T) {
	state := NewState()
	ctx := context.Background()
	if err := state.Apply(ctx, model.Commit{Changes: []model.Change{
		{Kind: model.Added, File: model.File{Path: "dir/a", Size: 1}},
		{Kind: model.Added, File: model.File{Path: "dir/b", Size: 2}},
	}}); err != nil {
		t.Fatal(err)
	}
	want := state.Tree()
	change := model.Commit{Changes: []model.Change{
		{Kind: model.Deleted, OldPath: "dir/a"},
		{Kind: model.Added, File: model.File{Path: "dir", Size: 5}},
	}}
	if err := state.Apply(ctx, change); err == nil {
		t.Fatal("accepted a file that would shadow dir/b")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := state.Apply(canceled, change); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Apply returned %v", err)
	}
	if got := state.Tree(); !reflect.DeepEqual(got, want) {
		t.Fatalf("failed Apply changed tree: got %+v, want %+v", got, want)
	}
}

func TestApplyRenameSwap(t *testing.T) {
	ctx := context.Background()
	state := NewState()
	a := model.File{Path: "left/a", Size: 3, ObjectID: "a"}
	b := model.File{Path: "right/b", Size: 8, ObjectID: "b"}
	if err := state.Apply(ctx, model.Commit{Changes: []model.Change{
		{Kind: model.Added, File: a},
		{Kind: model.Added, File: b},
	}}); err != nil {
		t.Fatal(err)
	}
	a.Path, b.Path = b.Path, a.Path
	if err := state.Apply(ctx, model.Commit{Changes: []model.Change{
		{Kind: model.Renamed, OldPath: b.Path, File: a},
		{Kind: model.Renamed, OldPath: a.Path, File: b},
	}}); err != nil {
		t.Fatal(err)
	}
	tree := state.Tree()
	if tree.Size != 11 || tree.Directories[0].Size != 8 || tree.Directories[1].Size != 3 {
		t.Fatalf("unexpected size totals after rename swap: %+v", tree)
	}
	if state.Files()[a.Path].ObjectID != "a" || state.Files()[b.Path].ObjectID != "b" {
		t.Fatalf("unexpected files after rename swap: %+v", state.Files())
	}
}
