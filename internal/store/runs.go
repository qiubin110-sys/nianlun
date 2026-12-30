package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// RunRecord is one finished run: proof the machine was alive that day.
//
// A run is not an observation, which is why it lives in its own file. The day
// nothing changed and the day nobody ran a command both produce zero events,
// and those two are completely different facts: one is stability, the other is
// neglect. A ledger that cannot tell them apart will lie to you exactly when it
// matters most.
type RunRecord struct {
	At      string `json:"at"` // RFC3339 of the run's start
	Objects int    `json:"objects"`
	Changed int    `json:"changed"`
	Same    int    `json:"same"`
	Skipped int    `json:"skipped"`
	Millis  int64  `json:"millis"`

	// Which objects took part in this run, and which of them failed to yield
	// anything. Without these two lists, an object that has been failing for
	// days looks exactly like one that keeps reporting "no change" — the same
	// ambiguity the heartbeat was built to remove, one level down.
	ObjectNames    []string `json:"object_names,omitempty"`
	SkippedObjects []string `json:"skipped_objects,omitempty"`
}

func (p Paths) RunsFile() string { return filepath.Join(p.DataDir(), "runs.jsonl") }

// AppendRun records one heartbeat.
func (p Paths) AppendRun(r RunRecord) error {
	return appendJSONL(p.RunsFile(), r)
}

// Runs reads every heartbeat, oldest first.
func (p Paths) Runs() ([]RunRecord, error) {
	var out []RunRecord
	err := scanJSONL(p.RunsFile(), func(line []byte, n int, v any) error {
		r := v.(*RunRecord)
		*r = RunRecord{}
		if err := json.Unmarshal(line, r); err != nil {
			return fmt.Errorf("%s:%d: %w", p.RunsFile(), n, err)
		}
		out = append(out, *r)
		return nil
	}, &RunRecord{})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out, nil
}
