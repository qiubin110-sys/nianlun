package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A false "change" is the one bug that would quietly destroy trust in the
// ledger, so normalisation is tested harder than anything else here.
func TestNormaliseKillsLineNoise(t *testing.T) {
	same := []string{
		"a\nb",
		"a\r\nb",
		"a\r\nb\r\n",
		"a\nb\n\n\n",
		"a \nb\t",
		"a\nb   \n",
	}
	want := "a\nb"
	for _, s := range same {
		if got := Normalise(s); got != want {
			t.Errorf("Normalise(%q) = %q, want %q", s, got, want)
		}
	}
}

func TestNormaliseKeepsInnerBlankLines(t *testing.T) {
	if got := Normalise("a\n\nb"); got != "a\n\nb" {
		t.Errorf("inner blank line lost: %q", got)
	}
}

func TestHashIsStableAndContentAddressed(t *testing.T) {
	h1 := Hash(Normalise("a\nb"))
	h2 := Hash(Normalise("a\r\nb\n"))
	if h1 != h2 {
		t.Errorf("same logical content produced two hashes: %s vs %s", h1, h2)
	}
	if len(h1) != 64 {
		t.Errorf("sha256 hex should be 64 chars, got %d", len(h1))
	}
	if Hash("a") == Hash("b") {
		t.Error("different content produced the same hash")
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	at := time.Date(2026, 12, 30, 9, 0, 0, 0, time.Local)
	body := "first\nsecond\n"

	rel, err := p.WriteSnapshot("probe", at, body)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.ToSlash(rel) != "objects/probe/snapshots/2026-12-30T09-00-00.txt" {
		t.Errorf("unexpected snapshot path: %s", rel)
	}
	got, err := p.ReadSnapshot(rel)
	if err != nil {
		t.Fatal(err)
	}
	if got != body {
		t.Errorf("evidence was not stored verbatim: %q", got)
	}
}

func TestLastHashPersists(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	if p.LastHash("x") != "" {
		t.Error("unseen object should have no hash")
	}
	if err := p.SaveHash("x", "abc"); err != nil {
		t.Fatal(err)
	}
	if got := p.LastHash("x"); got != "abc" {
		t.Errorf("LastHash = %q", got)
	}
}

func TestEventsAppendAndRead(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	for i := 0; i < 3; i++ {
		if err := p.AppendEvent(Event{At: "2026-12-30T09:00:00+08:00", Object: "x", Kind: "change", Hash: "h"}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := p.Events()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("read %d events, want 3", len(got))
	}
	if got[0].Object != "x" {
		t.Errorf("event did not round-trip: %+v", got[0])
	}
}

func TestEmptyLedgerIsNotAnError(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	if ev, err := p.Events(); err != nil || len(ev) != 0 {
		t.Errorf("missing events.jsonl should mean empty, got %v / %v", ev, err)
	}
	if cl, err := p.Claims(); err != nil || len(cl) != 0 {
		t.Errorf("missing claims.jsonl should mean empty, got %v / %v", cl, err)
	}
}

func TestRewriteClaimsKeepsAuditCopy(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	if err := p.AppendClaim(Claim{At: "2026-12-30T09:00:00+08:00", Text: "before", Verdict: ""}); err != nil {
		t.Fatal(err)
	}

	cl, err := p.Claims()
	if err != nil {
		t.Fatal(err)
	}
	cl[0].Verdict = "wrong"
	cl[0].Note = "told you"
	if err := p.RewriteClaims(cl); err != nil {
		t.Fatal(err)
	}

	after, err := p.Claims()
	if err != nil {
		t.Fatal(err)
	}
	if after[0].Verdict != "wrong" || after[0].Note != "told you" {
		t.Errorf("verdict not persisted: %+v", after[0])
	}

	prev := p.ClaimsFile() + ".prev"
	if _, err := os.Stat(prev); err != nil {
		t.Errorf("the pre-judgement version must be kept at %s: %v", prev, err)
	}
	b, _ := os.ReadFile(prev)
	if !os.IsNotExist(err) && len(b) == 0 {
		t.Error("audit copy is empty")
	}
}
