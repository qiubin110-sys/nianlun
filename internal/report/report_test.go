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
