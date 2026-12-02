package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/analysis"
	"github.com/achxn28/github-repo-timelapse/internal/api"
	"github.com/achxn28/github-repo-timelapse/internal/storage"
)

func main() {
	port := flag.Int("port", 8080, "local HTTP port")
	bind := flag.String("bind", "127.0.0.1", "IP address the API listens on")
	hideRecent := flag.Bool("hide-recent", false, "hide recent repository activity on shared instances")
	interval := flag.Int("snapshot-interval", analysis.DefaultSnapshotInterval, "commits between snapshots (0 disables snapshots)")
	database := flag.String("db", "", "path to the SQLite database (default: user config directory)")
	flag.Parse()
	if *port < 1 || *port > 65535 {
		log.Fatal("port must be between 1 and 65535")
	}
	if net.ParseIP(*bind) == nil {
		log.Fatal("bind must be an IP address")
	}
	if *interval < 0 {
		log.Fatal("snapshot interval must be nonnegative")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *database == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		*database = filepath.Join(dir, "github-time-lapse", "analyses.sqlite")
	}
	store, err := storage.Open(ctx, *database)
	if err != nil {
		log.Fatalf("open analysis database: %v", err)
	}
	defer store.Close()
	handler := api.New(ctx, store, api.Options{SnapshotInterval: *interval, HideRecent: *hideRecent})
	server := &http.Server{
		Addr: net.JoinHostPort(*bind, strconv.Itoa(*port)), Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
	}
	stopped := make(chan error, 1)
	go func() {
		log.Printf("timelapse API listening on http://%s", server.Addr)
		stopped <- server.ListenAndServe()
	}()

	select {
	case err := <-stopped:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			log.Print(err)
			_ = server.Close()
		}
	}
	handler.Wait()
}
