package report

import (
	"strings"
	"testing"

	"github.com/qiubin110-sys/nianlun/internal/store"
)

func TestDaysLate(t *testing.T) {
	cases := []struct {
		due, today string
		want       int
	}{
		{"2026-12-01", "2026-12-11", 10},
		{"2026-12-30", "2026-12-30", 0}, // due today is not late
		{"2027-01-29", "2026-12-30", 0}, // future
		{"", "2026-12-30", 0},           // no due date
		{"not-a-date", "2026-12-30", 0}, // a typo must not look like debt
	}
	for _, c := range cases {
		if got := daysLate(c.due, c.today); got != c.want {
			t.Errorf("daysLate(%q, %q) = %d, want %d", c.due, c.today, got, c.want)
		}
	}
}

func TestClaimsLeadWithOverdueDebt(t *testing.T) {
	claims := []store.Claim{
		{At: "2026-12-01T09:00:00+08:00", Text: "过期的那条", Due: "2026-12-05"},
		{At: "2026-12-02T09:00:00+08:00", Text: "还没到期的", Due: "2030-01-01"},
		{At: "2026-12-03T09:00:00+08:00", Text: "已经判过的", Due: "2026-12-04", Verdict: "wrong"},
	}

	got := Claims(claims, Filter{}, "2026-12-30")

	if !strings.Contains(got, "已过期未判 1") {
		t.Errorf("header should count overdue debt:\n%s", got)
	}
	if !strings.Contains(got, "欠账") {
		t.Errorf("overdue section missing:\n%s", got)
	}
	if !strings.Contains(got, "已过期 25 天") {
		t.Errorf("overdue claim should say how late it is:\n%s", got)
	}

	// The debt block must come before the full list, or nobody reads it.
	if strings.Index(got, "欠账") > strings.Index(got, "全部判断") {
		t.Errorf("debt must lead, not follow:\n%s", got)
	}
	// A claim that is already judged is never debt.
	debt := got[:strings.Index(got, "全部判断")]
	if strings.Contains(debt, "已经判过的") {
		t.Errorf("judged claim leaked into debt:\n%s", got)
	}
}

func TestClaimsEmpty(t *testing.T) {
	if got := Claims(nil, Filter{}, "2026-12-30"); !strings.Contains(got, "还没有记录过判断") {
		t.Errorf("empty ledger = %q", got)
	}
}

func TestHeartbeatEmpty(t *testing.T) {
	if got := Heartbeat(nil, "2026-12-30"); !strings.Contains(got, "还没有任何一次运行记录") {
		t.Errorf("empty heartbeat = %q", got)
	}
}

// A trigger that fires every half hour must not turn the heartbeat into a
// three-digit blur: the count belongs to today, the coverage belongs to the week.
func TestHeartbeatCountingForFrequentTriggers(t *testing.T) {
	runs := []store.RunRecord{
		{At: "2026-12-28T09:00:00+08:00", Millis: 10},
		{At: "2026-12-29T09:00:00+08:00", Millis: 10},
		{At: "2026-12-30T03:23:13+08:00", Millis: 11},
		{At: "2026-12-30T03:53:13+08:00", Millis: 12},
	}
	got := Heartbeat(runs, "2026-12-30")
	if !strings.Contains(got, "今天跑过 2 次") {
		t.Errorf("want today count 2:\n%s", got)
	}
	if !strings.Contains(got, "近 7 天覆盖 3 天") {
		t.Errorf("want 3 covered days:\n%s", got)
	}
	if !strings.Contains(got, "03:53") {
		t.Errorf("want last beat 03:53:\n%s", got)
	}
}

func TestHeartbeatSaysWhenItStopped(t *testing.T) {
	runs := []store.RunRecord{
		{At: "2026-12-27T23:10:00+08:00", Millis: 10},
	}
	got := Heartbeat(runs, "2026-12-30")
	if !strings.Contains(got, "今天还没跑") || !strings.Contains(got, "3 天前") {
		t.Errorf("stale heartbeat must say so:\n%s", got)
	}
	if !strings.Contains(got, "近 7 天覆盖 1 天") {
		t.Errorf("want coverage 1:\n%s", got)
	}
}

// A collector that keeps failing and an object that never changes look
// identical in the event log. The failing one has to be named.
func TestObjectHealthNamesTheFailingCollector(t *testing.T) {
	names := []string{"nianlun-self", "go-stable"}
	runs := []store.RunRecord{
		{At: "2026-12-30T03:23:00+08:00", ObjectNames: names, SkippedObjects: []string{"go-stable"}},
		{At: "2026-12-30T03:53:00+08:00", ObjectNames: names, SkippedObjects: []string{"go-stable"}},
		{At: "2026-12-30T04:23:00+08:00", ObjectNames: names},
	}
	got := ObjectHealth(runs, names, 20)

	if !strings.Contains(got, "go-stable") || !strings.Contains(got, "1/3 次成功") {
		t.Errorf("failing object must be named with its ratio:\n%s", got)
	}
	if !strings.Contains(got, "最后成功 04:23") {
		t.Errorf("must say when it last answered:\n%s", got)
	}
	if strings.Contains(got, "nianlun-self") {
		t.Errorf("healthy object must stay silent:\n%s", got)
	}
}

// An all-green board prints nothing: a section that always says "fine" is
// exactly the one the eye learns to skip.
func TestObjectHealthSilentWhenEveryObjectAnswers(t *testing.T) {
	names := []string{"a", "b"}
	runs := []store.RunRecord{
		{At: "2026-12-30T03:23:00+08:00", ObjectNames: names},
	}
	if got := ObjectHealth(runs, names, 20); got != "" {
		t.Errorf("clean board should print nothing, got %q", got)
	}
}

// Heartbeats from before the object lists existed meant "all took part".
func TestObjectHealthToleratesOldHeartbeats(t *testing.T) {
	names := []string{"a"}
	runs := []store.RunRecord{
		{At: "2026-12-29T09:00:00+08:00"}, // pre-lists heartbeat, no failures
	}
	if got := ObjectHealth(runs, names, 20); got != "" {
		t.Errorf("old heartbeat should not be read as failure, got %q", got)
	}
}

// An object that has never once answered must not be shown as "last success".
func TestObjectHealthNeverSucceeded(t *testing.T) {
	names := []string{"go-stable"}
	runs := []store.RunRecord{
		{At: "2026-12-30T03:23:00+08:00", ObjectNames: names, SkippedObjects: []string{"go-stable"}},
	}
	got := ObjectHealth(runs, names, 20)
	if !strings.Contains(got, "从未成功") {
		t.Errorf("never-succeeded object must say so:\n%s", got)
	}
}

// No recovery yet is the normal state, and it prints nothing — same rule as the
// object-health board.
func TestLockRecoveriesSilentWhenNoneHappened(t *testing.T) {
	if got := LockRecoveries(nil, 5); got != "" {
		t.Errorf("clean board should print nothing, got %q", got)
	}
}

// A recovered lock has to name the holder, when it was taken, and how long the
// door stood blocked: those three are the whole evidence that the tick was
// running and recording nothing.
func TestLockRecoveriesNamesTheDeadHolder(t *testing.T) {
	recs := []store.LockRecovery{{
		RecoveredAt: "2026-12-31T03:55:46+08:00",
		PID:         4776,
		TakenAt:     "2026-12-30T15:53:18+08:00",
		AgeSeconds:  43348,
	}}
	got := LockRecoveries(recs, 5)
	for _, want := range []string{"4776", "12-30 15:53", "12 小时 2 分钟"} {
		if !strings.Contains(got, want) {
			t.Errorf("receipt should mention %q:\n%s", want, got)
		}
	}
}
