package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLockIsExclusive(t *testing.T) {
	p := Paths{Root: t.TempDir()}

	release, err := p.Lock()
	if err != nil {
		t.Fatalf("first lock should succeed: %v", err)
	}

	if _, err := p.Lock(); err == nil {
		t.Fatal("second lock must fail while the first is held")
	}

	release()

	if _, err := os.Stat(p.DataDir() + "/.lock"); !os.IsNotExist(err) {
		t.Errorf("lock file should be gone after release, stat err = %v", err)
	}

	again, err := p.Lock()
	if err != nil {
		t.Fatalf("lock should be available again after release: %v", err)
	}
	again()
}

// A lock left behind by a killed run used to be reported to nobody and left in
// place. On 2026-12-30 that cost twelve hours: every tick exited zero on this
// error and the ledger stayed empty. An old lock now gets pushed open.
func TestOrphanLockIsRecovered(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	if err := os.MkdirAll(p.DataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(p.DataDir(), ".lock")
	if err := os.WriteFile(path, []byte("pid=4776 at=2026-12-30T15:53:18+08:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-90 * time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	release, err := p.Lock()
	if err != nil {
		t.Fatalf("an orphaned lock must be recovered, got %v", err)
	}
	release()

	recs, err := p.Recoveries()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("want 1 recovery receipt, got %d", len(recs))
	}
	if recs[0].PID != 4776 {
		t.Errorf("receipt should carry the dead holder's pid, got %d", recs[0].PID)
	}
	if recs[0].TakenAt == "" {
		t.Error("receipt should carry when the orphaned lock was taken")
	}
	if recs[0].AgeSeconds < 3600 {
		t.Errorf("receipt should carry how long it was stuck, got %.0fs", recs[0].AgeSeconds)
	}
}

// The recovery must not turn into lock-stripping: a lock the current run just
// took is a real neighbour, and stealing it would corrupt the ledger.
func TestFreshLockIsNotStolen(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	release, err := p.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if _, err := p.Lock(); err == nil {
		t.Fatal("a lock younger than staleAfter must not be stolen")
	}
	if recs, _ := p.Recoveries(); len(recs) != 0 {
		t.Errorf("no receipt should be written when nothing was recovered, got %d", len(recs))
	}
}
