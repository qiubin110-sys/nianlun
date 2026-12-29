// Package report renders history back out. Read-only by design: nothing here
// mutates evidence.
package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/qiubin110-sys/nianlun/internal/store"
)

// Filter narrows a report.
type Filter struct {
	Object string // empty = all
	Since  string // YYYY-MM-DD inclusive, "" = from the beginning
	Until  string // YYYY-MM-DD inclusive, "" = until now
}

func (f Filter) match(at, object string) bool {
	if f.Object != "" && object != f.Object {
		return false
	}
	day := at
	if len(day) > 10 {
		day = day[:10]
	}
	if f.Since != "" && day < f.Since {
		return false
	}
	if f.Until != "" && day > f.Until {
		return false
	}
	return true
}

// Events renders a chronological log. Grouped by day, one line per change,
// because that is the shape a person can actually read ten years later.
func Events(events []store.Event, f Filter) string {
	var b strings.Builder
	day := ""
	shown := 0
	for _, ev := range events {
		if !f.match(ev.At, ev.Object) {
			continue
		}
		d := ev.At
		if len(d) > 10 {
			d = d[:10]
		}
		if d != day {
			day = d
			fmt.Fprintf(&b, "\n### %s\n\n", d)
		}
		shown++
		t := ev.At
		if len(t) >= 16 {
			t = t[11:16]
		}
		mark := "  "
		if ev.Kind == "first" {
			mark = "＋"
		}
		fmt.Fprintf(&b, "- %s %s `%s` %s\n", mark, t, ev.Object, ev.OneLine)
	}
	if shown == 0 {
		return "（没有匹配的观察记录）\n"
	}
	return strings.TrimLeft(b.String(), "\n")
}

// daysLate returns how many days a due date is in the past, or 0 if it is not
// yet due. Dates are YYYY-MM-DD; an unparseable date counts as not due, because
// a typo must never masquerade as debt.
func daysLate(due, today string) int {
	d, err := time.ParseInLocation("2006-01-02", due, time.Local)
	if err != nil {
		return 0
	}
	t, err := time.ParseInLocation("2006-01-02", today, time.Local)
	if err != nil {
		return 0
	}
	n := int(t.Sub(d).Hours() / 24)
	if n <= 0 {
		return 0
	}
	return n
}

// Heartbeat reports whether the machine has actually been running. Silence in
// the event log is ambiguous — "nothing changed" and "nobody ran it" look
// identical from the outside — and this line is what removes the ambiguity.
//
// Once the trigger fires more than once a day, the old "N runs in 7 days"
// figure stops meaning anything: 48 beats a day turns it into a three-digit
// blur where a missed hour is invisible. So the line reports three separate
// things instead — how many times today, how many distinct days this week, and
// when the last beat landed.
func Heartbeat(runs []store.RunRecord, today string) string {
	if len(runs) == 0 {
		return "心跳：还没有任何一次运行记录——这份台账目前只证明它被创建过。\n"
	}
	last := runs[len(runs)-1]
	day := last.At
	if len(day) > 10 {
		day = day[:10]
	}
	clock := last.At
	if len(clock) >= 16 {
		clock = clock[11:16]
	}

	todayRuns := 0
	days := make(map[string]struct{}, len(runs))
	for _, r := range runs {
		d := r.At
		if len(d) > 10 {
			d = d[:10]
		}
		days[d] = struct{}{}
		if d == today {
			todayRuns++
		}
	}
	cover := 0
	for d := range days {
		if daysLate(d, today) < 7 {
			cover++
		}
	}

	switch late := daysLate(day, today); late {
	case 0:
		return fmt.Sprintf("心跳：今天跑过 %d 次（最近一次 %s）· 近 7 天覆盖 %d 天 · 用时 %d ms\n", todayRuns, clock, cover, last.Millis)
	case 1:
		return fmt.Sprintf("心跳：**今天还没跑**，最近一次在昨天 %s · 近 7 天覆盖 %d 天\n", clock, cover)
	default:
		return fmt.Sprintf("心跳：**今天还没跑**，最近一次在 %d 天前（%s %s）· 近 7 天覆盖 %d 天\n", late, day, clock, cover)
	}
}

// Claims renders the museum of errors. Overdue claims come first and carry the
// number of days they are late: a ledger whose debt is invisible is decoration.
func Claims(claims []store.Claim, f Filter, today string) string {
	var live []store.Claim
	pending, right, wrong, late := 0, 0, 0, 0
	for _, c := range claims {
		if !f.match(c.At, "") {
			continue
		}
		switch c.Verdict {
		case "right":
			right++
		case "wrong":
			wrong++
		default:
			pending++
			if daysLate(c.Due, today) > 0 {
				late++
			}
		}
		live = append(live, c)
	}
	if len(live) == 0 {
		return "（还没有记录过判断）\n"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "待判 %d · 判对 %d · 判错 %d", pending, right, wrong)
	if late > 0 {
		fmt.Fprintf(&b, " · **已过期未判 %d**", late)
	}
	b.WriteString("\n")

	if late > 0 {
		b.WriteString("\n### 欠账（过了截止日还没判）\n\n")
		for i, c := range live {
			if c.Verdict != "" || daysLate(c.Due, today) == 0 {
				continue
			}
			fmt.Fprintf(&b, "- 第 %d 条｜**已过期 %d 天**（截止 %s）｜%s\n", i+1, daysLate(c.Due, today), c.Due, c.Text)
			if c.Expect != "" {
				fmt.Fprintf(&b, "  预期：%s\n", c.Expect)
			}
			// A reminder without the action next to it only manufactures guilt.
			fmt.Fprintf(&b, "  → 现在就能判：`nianlun judge --index %d --verdict right|wrong|unclear`\n", i+1)
		}
	}

	b.WriteString("\n### 全部判断\n\n")
	for _, c := range live {
		v := c.Verdict
		if v == "" {
			v = "待判"
		}
		fmt.Fprintf(&b, "- %s [%s] %s", c.At[:10], v, c.Text)
		if c.Expect != "" {
			fmt.Fprintf(&b, "；预期：%s", c.Expect)
		}
		if c.Due != "" {
			fmt.Fprintf(&b, "；截止 %s", c.Due)
			if d := daysLate(c.Due, today); d > 0 && c.Verdict == "" {
				fmt.Fprintf(&b, "（过期 %d 天）", d)
			}
		}
		if c.Note != "" {
			fmt.Fprintf(&b, "；备注：%s", c.Note)
		}
		b.WriteString("\n")
	}
	return b.String()
}
