package laravelgo

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// raceResourceYAML is a minimal valid resource used by the loader race tests.
const raceResourceYAML = `
resource: widgets
table: widgets
label: Widgets
`

// TestSchemaLoaderConcurrentAccess reproduces the SchemaLoader data race:
// in dev mode ensure() swaps l.resources on every access while Get,
// Resources and Navigation read the same map. Run with -race: without
// synchronization the detector reports a race (and the runtime may fatal
// with "concurrent map read and map write").
func TestSchemaLoaderConcurrentAccess(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "widgets.yaml"), []byte(raceResourceYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	const (
		goroutines = 8
		iterations = 40
	)

	// hammer runs fn from many goroutines released at once so loads and
	// reads overlap instead of relying on luck.
	hammer := func(t *testing.T, fn func()) {
		t.Helper()
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(goroutines)
		for i := 0; i < goroutines; i++ {
			go func() {
				defer wg.Done()
				<-start
				for j := 0; j < iterations; j++ {
					fn()
				}
			}()
		}
		close(start)
		wg.Wait()
	}

	t.Run("dev hot reload", func(t *testing.T) {
		l := NewSchemaLoader(dir, true) // dev: every access re-scans the directory
		hammer(t, func() {
			l.Get("widgets")
			l.Resources()
			l.Navigation("/admin", nil)
		})
	})

	t.Run("explicit reload", func(t *testing.T) {
		l := NewSchemaLoader(dir, false)
		if err := l.Load(); err != nil {
			t.Fatal(err)
		}
		hammer(t, func() {
			// Every goroutine reloads and reads, so Load's map swap races
			// with the map reads in the other goroutines.
			if err := l.Load(); err != nil {
				t.Error(err)
				return
			}
			l.Get("widgets")
			l.Resources()
			l.Navigation("/admin", nil)
		})
	})
}
