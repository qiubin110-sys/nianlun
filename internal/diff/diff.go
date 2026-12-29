// Package diff compares two snapshots in the crudest way that is still
// correct: strip the common prefix and suffix, count what is left.
//
// This is intentionally not a Myers diff. The job is not to produce a pretty
// patch, it is to answer "did anything change, how much, and where does it
// start" reproducibly and without a dependency. A real diff can be computed
// later from the stored snapshots, because both sides are always kept.
package diff

import "strings"

// Result summarises the change between two normalised snapshots.
type Result struct {
	Added   int    // lines present in b, absent in a
	Removed int    // lines present in a, absent in b
	FirstAt int    // 1-based line number where the change starts in b
	Sample  string // first meaningful line that appeared, for the one-liner
}

// Lines compares two normalised strings.
func Lines(a, b string) Result {
	al := split(a)
	bl := split(b)
	p := 0
	for p < len(al) && p < len(bl) && al[p] == bl[p] {
		p++
	}
	s := 0
	for s < len(al)-p && s < len(bl)-p && al[len(al)-1-s] == bl[len(bl)-1-s] {
		s++
	}
	r := Result{
		Added:   len(bl) - p - s,
		Removed: len(al) - p - s,
		FirstAt: p + 1,
	}
	if p < len(bl) {
		for _, line := range bl[p : len(bl)-s] {
			t := strings.TrimSpace(line)
			if t == "" {
				continue
			}
			if len(t) > 120 {
				t = t[:120] + "..."
			}
			r.Sample = t
			break
		}
	}
	return r
}

func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// Summarise turns a Result into one factual sentence. No adjectives, no model
// prose: if the numbers are wrong the sentence must be wrong too.
func (r Result) Summarise() string {
	switch {
	case r.Added == 0 && r.Removed == 0:
		return "无变化"
	case r.Added > 0 && r.Removed == 0:
		return "新增 " + itoa(r.Added) + " 行，自第 " + itoa(r.FirstAt) + " 行起"
	case r.Added == 0 && r.Removed > 0:
		return "删除 " + itoa(r.Removed) + " 行，自第 " + itoa(r.FirstAt) + " 行起"
	default:
		return "新增 " + itoa(r.Added) + " 行、删除 " + itoa(r.Removed) + " 行，自第 " + itoa(r.FirstAt) + " 行起"
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
