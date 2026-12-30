package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Lock keeps two runs from interleaving. A second run would append its own
// event and overwrite last_hash while the first is still working, which can
// leave a hash that does not match the snapshot beside it — a lie in the
// ledger. Rather than locking per file, one root gets one lock.
//
// v0.7.0: a lock left behind by a killed run stops being a message to a human.
//
// On 2026-12-30 at 15:53 a run died holding the lock. Every tick after it
// printed 「另一个 nianlun 正在运行」 into a log nobody reads, exited zero, and
// recorded nothing: twenty-five ticks, twelve hours, an empty ledger. Until
// then the engine could see that its own door was blocked and could not open
// it — it had opinions about its state and no hands. Worse, the failure looked
// identical to a sleeping machine from the outside, which is the exact
// ambiguity this project exists to remove.
//
// So a lock older than staleAfter is treated as an orphan and recovered, and
// the recovery is written down. The bound is time only, not a liveness probe:
// one run is bounded by the per-object timeout in nianlun.json (120s × at most
// five objects), so half an hour cannot be honest work. Stealing a lock from a
// genuinely slow run costs one duplicated snapshot; leaving it in place costs
// the whole night outside the door. The cheaper mistake wins.
const staleAfter = 30 * time.Minute

// LockRecovery is the receipt for pushing a door open. It lives in
// data/lock_recoveries.jsonl — append-only, beside the events, because a
// recovery is a thing that happened, not a log line.
type LockRecovery struct {
	RecoveredAt string  `json:"recovered_at"`
	PID         int     `json:"pid,omitempty"`
	TakenAt     string  `json:"taken_at,omitempty"`
	AgeSeconds  float64 `json:"age_sec"`
}

func (p Paths) lockPath() string     { return filepath.Join(p.DataDir(), ".lock") }
func (p Paths) recoveryPath() string { return filepath.Join(p.DataDir(), "lock_recoveries.jsonl") }

// Lock takes the root lock, or recovers an orphaned one. The returned function
// releases it.
func (p Paths) Lock() (func(), error) {
	path := p.lockPath()
	if err := os.MkdirAll(p.DataDir(), 0o755); err != nil {
		return nil, err
	}

	f, err := p.createLock(path)
	if err == nil {
		return p.finishLock(f, path), nil
	}

	fi, statErr := os.Stat(path)
	if statErr != nil {
		return nil, fmt.Errorf("无法加锁 %s：%v", path, err)
	}
	age := time.Since(fi.ModTime())
	if age <= staleAfter {
		return nil, fmt.Errorf("另一个 nianlun 正在运行（锁 %s，已持有 %s）；等它结束", path, humanAge(age))
	}

	// Orphan: whoever held this is gone, and waiting for a human to delete the
	// file means waiting forever. Write down what was left behind, then take it.
	rec := p.readHolder(path)
	rec.RecoveredAt = time.Now().Format(time.RFC3339)
	rec.AgeSeconds = age.Seconds()
	if rmErr := os.Remove(path); rmErr != nil {
		return nil, fmt.Errorf("锁 %s 已孤儿化（%s）但删不掉：%w", path, humanAge(age), rmErr)
	}
	p.appendRecovery(rec)

	f, err = p.createLock(path)
	if err != nil {
		return nil, fmt.Errorf("已回收孤儿锁，但仍无法加锁 %s：%w", path, err)
	}
	fmt.Fprintf(os.Stderr, "· 回收了一把孤儿锁（%s 起，%s）\n", rec.TakenAt, humanAge(age))
	return p.finishLock(f, path), nil
}

func (p Paths) createLock(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
}

func (p Paths) finishLock(f *os.File, path string) func() {
	fmt.Fprintf(f, "pid=%d at=%s\n", os.Getpid(), time.Now().Format(time.RFC3339))
	f.Close()
	return func() { _ = os.Remove(path) }
}

// readHolder pulls the pid and timestamp out of a lock file. The file is one
// line with two space-separated fields ("pid=4776 at=…"), so it is split on
// whitespace, not on lines. Anything unparsable stays zero: a receipt with holes
// beats no receipt.
func (p Paths) readHolder(path string) LockRecovery {
	var rec LockRecovery
	data, err := os.ReadFile(path)
	if err != nil {
		return rec
	}
	for _, field := range strings.Fields(string(data)) {
		switch {
		case strings.HasPrefix(field, "pid="):
			if n, convErr := strconv.Atoi(strings.TrimPrefix(field, "pid=")); convErr == nil {
				rec.PID = n
			}
		case strings.HasPrefix(field, "at="):
			rec.TakenAt = strings.TrimPrefix(field, "at=")
		}
	}
	return rec
}

// appendRecovery writes the receipt. A failed write must not block the run that
// just recovered the lock: the observation matters more than its paperwork.
func (p Paths) appendRecovery(rec LockRecovery) {
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	f, err := os.OpenFile(p.recoveryPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}

// Recoveries reads the receipts, oldest first.
func (p Paths) Recoveries() ([]LockRecovery, error) {
	data, err := os.ReadFile(p.recoveryPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []LockRecovery
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		var rec LockRecovery
		if json.Unmarshal([]byte(line), &rec) != nil {
			continue
		}
		out = append(out, rec)
	}
	return out, nil
}

// humanAge renders a duration the way a person would say it out loud.
func humanAge(d time.Duration) string {
	if d >= time.Hour {
		return fmt.Sprintf("%d 小时 %d 分钟", int(d.Hours()), int(d.Minutes())%60)
	}
	if d >= time.Minute {
		return fmt.Sprintf("%d 分钟", int(d.Minutes()))
	}
	return fmt.Sprintf("%d 秒", int(d.Seconds()))
}
