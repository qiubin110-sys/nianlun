package store

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Lock keeps two runs from interleaving. A second run would append its own
// event and overwrite last_hash while the first is still working, which can
// leave a hash that does not match the snapshot beside it — a lie in the
// ledger. Rather than locking per file, one root gets one lock.
//
// A lock older than two hours is reported as possibly stale instead of being
// stolen: a slow observation (a big page, a slow endpoint) must not lose its
// lock to the next tick.
func (p Paths) Lock() (func(), error) {
	path := filepath.Join(p.DataDir(), ".lock")
	if err := os.MkdirAll(p.DataDir(), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if fi, statErr := os.Stat(path); statErr == nil && time.Since(fi.ModTime()) > 2*time.Hour {
			return nil, fmt.Errorf("另一个 nianlun 正在运行（锁 %s 已超过 2 小时，可能是残留；确认没有进程在跑之后删掉它）", path)
		}
		return nil, fmt.Errorf("另一个 nianlun 正在运行（锁 %s）；等它结束，或确认后删掉该文件", path)
	}
	fmt.Fprintf(f, "pid=%d at=%s\n", os.Getpid(), time.Now().Format(time.RFC3339))
	f.Close()
	return func() { _ = os.Remove(path) }, nil
}
