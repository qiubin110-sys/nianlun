package diff

import "testing"

func TestLines(t *testing.T) {
	cases := []struct {
		name              string
		a, b              string
		add, del, firstAt int
	}{
		{"same", "a\nb\nc", "a\nb\nc", 0, 0, 4},
		{"append at tail", "a\nb", "a\nb\nc", 1, 0, 3},
		{"insert at head", "b\nc", "a\nb\nc", 1, 0, 1},
		{"replace in middle", "a\nb\nc", "a\nX\nc", 1, 1, 2},
		{"everything replaced", "a", "z", 1, 1, 1},
		{"empty to one line", "", "a", 1, 0, 1},
	}
	for _, c := range cases {
		r := Lines(c.a, c.b)
		if r.Added != c.add || r.Removed != c.del || r.FirstAt != c.firstAt {
			t.Errorf("%s: got added=%d removed=%d firstAt=%d, want %d/%d/%d",
				c.name, r.Added, r.Removed, r.FirstAt, c.add, c.del, c.firstAt)
		}
	}
}

func TestSampleIsFirstNewLine(t *testing.T) {
	r := Lines("a\nb", "a\nb\nhello\nworld")
	if r.Sample != "hello" {
		t.Errorf("sample = %q, want %q", r.Sample, "hello")
	}
}

func TestSampleSkipsBlankLines(t *testing.T) {
	r := Lines("a", "a\n\nreal")
	if r.Sample != "real" {
		t.Errorf("sample = %q, want %q", r.Sample, "real")
	}
}

func TestSummarise(t *testing.T) {
	if got := (Result{}).Summarise(); got != "无变化" {
		t.Errorf("no change = %q", got)
	}
	if got := (Result{Added: 2, FirstAt: 3}).Summarise(); got != "新增 2 行，自第 3 行起" {
		t.Errorf("added = %q", got)
	}
	if got := (Result{Removed: 1, FirstAt: 5}).Summarise(); got != "删除 1 行，自第 5 行起" {
		t.Errorf("removed = %q", got)
	}
	if got := (Result{Added: 1, Removed: 2, FirstAt: 7}).Summarise(); got != "新增 1 行、删除 2 行，自第 7 行起" {
		t.Errorf("both = %q", got)
	}
}
