package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/analysis"
	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
	"github.com/achxn28/github-repo-timelapse/internal/model"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) (runErr error) {
	flags := flag.NewFlagSet("timelapse", flag.ContinueOnError)
	flags.SetOutput(stderr)
	selected := flags.String("commit", "", "one-based commit number (default: latest)")
	list := flags.Bool("list", false, "list commits in first-parent order")
	timeout := flags.Duration("timeout", 5*time.Minute, "time limit for cloning and analysis")
	maxBytes := flags.Int64("max-clone-bytes", gitstore.DefaultMaxBytes, "temporary clone size limit in bytes")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: timelapse [flags] <GitHub repository>")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return fmt.Errorf("invalid arguments: %w", err)
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return errors.New("provide one GitHub repository")
	}
	if *timeout <= 0 || *maxBytes <= 0 {
		return errors.New("timeout and clone size limit must be positive")
	}
	var commitNumber int
	if *selected != "" {
		var err error
		commitNumber, err = strconv.Atoi(*selected)
		if err != nil || commitNumber < 1 || *list {
			return errors.New("commit must be a positive integer and cannot be used with -list")
		}
	}
	id, err := gitstore.ParseIdentifier(flags.Arg(0))
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	repo, err := gitstore.Clone(ctx, id, gitstore.CloneOptions{MaxBytes: *maxBytes})
	if err != nil {
		return err
	}
	defer func() {
		runErr = errors.Join(runErr, repo.Close())
	}()
	history, err := analysis.FromRepository(ctx, repo)
	if err != nil {
		return err
	}

	output := bufio.NewWriter(stdout)
	fmt.Fprintf(output, "%s on %q (%d commits)\n", id, repo.DefaultBranch(), history.Len())
	if *list {
		for index := range history.Len() {
			if err := ctx.Err(); err != nil {
				return err
			}
			commit, err := history.Commit(index)
			if err != nil {
				return err
			}
			subject, _, _ := strings.Cut(commit.Message, "\n")
			fmt.Fprintf(output, "%d\t%s\t%s\t%q\t%q\n", index+1, commit.Hash,
				commit.AuthoredAt.Format(time.RFC3339), commit.Author, subject)
		}
		return output.Flush()
	}
	if commitNumber == 0 {
		commitNumber = history.Len()
	}
	commit, err := history.Commit(commitNumber - 1)
	if err != nil {
		return err
	}
	state, err := history.StateAt(ctx, commitNumber-1)
	if err != nil {
		return err
	}
	fmt.Fprintf(output, "Commit %d: %s\nAuthor: %q\nDate: %s\nMessage: %q\n",
		commitNumber, commit.Hash, commit.Author, commit.AuthoredAt.Format(time.RFC3339), commit.Message)
	fmt.Fprintf(output, "\nChanges (%d)\n", len(commit.Changes))
	for _, change := range commit.Changes {
		switch change.Kind {
		case model.Deleted:
			fmt.Fprintf(output, "  %s %q\n", change.Kind, change.OldPath)
		case model.Renamed:
			fmt.Fprintf(output, "  %s %q -> %q\n", change.Kind, change.OldPath, change.File.Path)
		default:
			fmt.Fprintf(output, "  %s %q\n", change.Kind, change.File.Path)
		}
	}
	fmt.Fprintf(output, "\nTree (%d files)\n", state.FileCount())
	printTree(output, state.Tree(), "")
	return output.Flush()
}

func printTree(w io.Writer, dir model.Directory, indent string) {
	fmt.Fprintf(w, "%s%q/ (%d bytes)\n", indent, dir.Name, dir.Size)
	indent += "  "
	for _, child := range dir.Directories {
		printTree(w, child, indent)
	}
	for _, file := range dir.Files {
		fmt.Fprintf(w, "%s%q (%d bytes, %s", indent, file.Name, file.Size, file.Mode)
		switch {
		case file.Binary:
			fmt.Fprint(w, ", binary")
		case file.Language != "":
			fmt.Fprintf(w, ", %s", file.Language)
		}
		fmt.Fprintln(w, ")")
	}
}
