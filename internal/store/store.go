// Package store is the append-only record layer.
//
// Doctrine (deliberate, see README): plain text is the source of truth.
// events.jsonl and the snapshot files are the only irreplaceable data; the
// journal markdown is rendered from them and can always be rebuilt. Nothing
// here is a binary database format that could rot, and every line is readable
// with `type` / `cat` / `git diff` in 2036.
package store

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Event is one observation. Written as a single JSONL line.
type Event struct {
	At       string `json:"at"`     // RFC3339, local time with offset
	Object   string `json:"object"` // object name
	Kind     string `json:"kind"`   // "first" | "change"
	Hash     string `json:"hash"`   // sha256 of the normalised snapshot
	PrevHash string `json:"prev_hash,omitempty"`
	Added    int    `json:"added"`    // lines added in this change
	Removed  int    `json:"removed"`  // lines removed in this change
	OneLine  string `json:"one_line"` // factual description, not model prose
	Snapshot string `json:"snapshot"` // path relative to data/, the evidence
	Bytes    int    `json:"bytes"`
}

// Claim is one falsifiable judgement. The "museum of errors" table.
type Claim struct {
	At      string `json:"at"`
	Text    string `json:"text"`    // what I believe
	Expect  string `json:"expect"`  // what should be observable if true
	Due     string `json:"due"`     // YYYY-MM-DD, when to judge it
	Verdict string `json:"verdict"` // "", "right", "wrong", "unclear"
	Note    string `json:"note,omitempty"`
}

// Paths resolves the on-disk layout under a root directory.
type Paths struct{ Root string }

func (p Paths) DataDir() string              { return filepath.Join(p.Root, "data") }
func (p Paths) EventsFile() string           { return filepath.Join(p.DataDir(), "events.jsonl") }
func (p Paths) ClaimsFile() string           { return filepath.Join(p.DataDir(), "claims.jsonl") }
func (p Paths) ObjectDir(name string) string { return filepath.Join(p.DataDir(), "objects", name) }
func (p Paths) SnapDir(name string) string   { return filepath.Join(p.ObjectDir(name), "snapshots") }
func (p Paths) HashFile(name string) string  { return filepath.Join(p.ObjectDir(name), "last_hash") }
func (p Paths) JournalDir() string           { return filepath.Join(p.Root, "journal") }
func (p Paths) JournalDay(t time.Time) string {
	return filepath.Join(p.JournalDir(), t.Format("2006"), t.Format("01"), t.Format("2006-01-02")+".md")
}

// Hash is the change-detection primitive. Same bytes in, same hash out, forever.
func Hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// Normalise makes comparison robust against line-ending and trailing-newline
// noise, which is otherwise the #1 source of fake "changes".
func Normalise(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// LastHash returns the previous snapshot hash, or "" when unseen.
func (p Paths) LastHash(name string) string {
	b, err := os.ReadFile(p.HashFile(name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// SaveHash records the hash of the snapshot just accepted.
func (p Paths) SaveHash(name, hash string) error {
	if err := os.MkdirAll(p.ObjectDir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p.HashFile(name), []byte(hash+"\n"), 0o644)
}

// WriteSnapshot stores the evidence verbatim and returns its data-relative path.
func (p Paths) WriteSnapshot(name string, t time.Time, body string) (string, error) {
	dir := p.SnapDir(name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	file := t.Format("2006-01-02T15-04-05") + ".txt"
	full := filepath.Join(dir, file)
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join("objects", name, "snapshots", file)), nil
}

// ReadSnapshot loads evidence by its data-relative path.
func (p Paths) ReadSnapshot(rel string) (string, error) {
	b, err := os.ReadFile(filepath.Join(p.DataDir(), filepath.FromSlash(rel)))
	return string(b), err
}

// AppendEvent adds one event line.
func (p Paths) AppendEvent(ev Event) error {
	return appendJSONL(p.EventsFile(), ev)
}

// AppendClaim adds one claim line.
func (p Paths) AppendClaim(c Claim) error {
	return appendJSONL(p.ClaimsFile(), c)
}

func appendJSONL(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// Events reads every event, oldest first. A corrupt line is reported with its
// line number rather than silently skipped: losing history silently is the one
// failure mode this project must never have.
func (p Paths) Events() ([]Event, error) {
	var out []Event
	err := scanJSONL(p.EventsFile(), func(line []byte, n int, v any) error {
		ev := v.(*Event)
		*ev = Event{} // never let a previous record leak into this one
		if err := json.Unmarshal(line, ev); err != nil {
			return fmt.Errorf("%s:%d: %w", p.EventsFile(), n, err)
		}
		out = append(out, *ev)
		return nil
	}, &Event{})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out, nil
}

// RewriteClaims replaces the whole claims file atomically. Used only when
// closing a claim with a verdict: evidence files are append-only, the claim
// ledger is the one thing allowed to be revised, and a backup of the old file
// is kept beside it so the revision is itself auditable.
func (p Paths) RewriteClaims(claims []Claim) error {
	path := p.ClaimsFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if b, err := os.ReadFile(path); err == nil {
		_ = os.WriteFile(path+".prev", b, 0o644)
	}
	var buf strings.Builder
	for _, c := range claims {
		line, err := json.Marshal(c)
		if err != nil {
			return err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(buf.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Claims reads every claim, oldest first.
func (p Paths) Claims() ([]Claim, error) {
	var out []Claim
	err := scanJSONL(p.ClaimsFile(), func(line []byte, n int, v any) error {
		c := v.(*Claim)
		*c = Claim{} // never let a previous record leak into this one
		if err := json.Unmarshal(line, c); err != nil {
			return fmt.Errorf("%s:%d: %w", p.ClaimsFile(), n, err)
		}
		out = append(out, *c)
		return nil
	}, &Claim{})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out, nil
}

func scanJSONL(path string, fn func(line []byte, n int, v any) error, proto any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	n := 0
	for sc.Scan() {
		n++
		line := sc.Bytes()
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		if err := fn(line, n, proto); err != nil {
			return err
		}
	}
	return sc.Err()
}
