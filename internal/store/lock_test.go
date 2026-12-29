package store

import (
	"os"
	"testing"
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
