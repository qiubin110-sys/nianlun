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
