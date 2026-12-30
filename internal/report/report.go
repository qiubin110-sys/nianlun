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

// ObjectHealth answers the question the heartbeat cannot: which object stopped
// answering. A collector that fails and an object that never changes both leave
// the event log empty, and from the outside those two are indistinguishable —
// the same ambiguity the heartbeat exists to remove, one level down.
//
// Only objects that failed at least once inside the window are listed. A clean
// board prints nothing, because a section that always says "all fine" gets
// skipped by the eye exactly when it matters.
func ObjectHealth(runs []store.RunRecord, names []string, window int) string {
	if len(runs) == 0 || len(names) == 0 {
		return ""
	}
	if window <= 0 {
		window = 20
	}

	type stat struct {
		took, failed int
		lastOK       string
	}
	stats := make(map[string]*stat, len(names))
	for _, n := range names {
		stats[n] = &stat{}
	}

	for i := len(runs) - 1; i >= 0; i-- {
		r := runs[i]
		// Heartbeats written before v0.6.0 carry no object lists; they meant
		// "every configured object took part, none failed".
		participants := r.ObjectNames
		if len(participants) == 0 {
			participants = names
		}
		failed := make(map[string]bool, len(r.SkippedObjects))
		for _, n := range r.SkippedObjects {
			failed[n] = true
		}
		for _, n := range participants {
			st, ok := stats[n]
			if !ok || st.took >= window {
				continue
			}
			st.took++
			if failed[n] {
				st.failed++
			} else if st.lastOK == "" {
				st.lastOK = clockOf(r.At)
			}
		}
	}

	var bad []string
	for _, n := range names {
		st := stats[n]
		if st.took == 0 || st.failed == 0 {
			continue
		}
		last := st.lastOK
		if last == "" {
			last = "从未成功"
		} else {
			last = "最后成功 " + last
		}
		bad = append(bad, fmt.Sprintf("- ⚠ %s  %d/%d 次成功（%s）—— 它报「无变化」时不代表稳定\n", n, st.took-st.failed, st.took, last))
	}
	if len(bad) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### 对象健康（近 %d 次参与）\n", window)
	for _, line := range bad {
		b.WriteString(line)
	}
	return b.String()
}

// clockOf pulls HH:MM out of an RFC3339 timestamp, keeping the rest verbatim
// when the string is not what we expect.
func clockOf(at string) string {
	if len(at) >= 16 {
		return at[11:16]
	}
	return at
}

// LockRecoveries answers a third kind of absence — one the heartbeat and the
// object health both read as silence. A stale lock keeps the engine out of its
// own door: every tick exits zero, writes one more line into a log, and records
// nothing, so the gap it leaves looks exactly like a machine that was asleep.
// On 2026-12-30 that cost twelve hours and twenty-five ticks of pretending.
//
// Silence here is the normal state — no orphan recovered yet. Only recoveries
// are printed, for the same reason the object-health section stays quiet when
// everything is fine.
func LockRecoveries(recs []store.LockRecovery, window int) string {
	if len(recs) == 0 {
		return ""
	}
	if window <= 0 {
		window = 5
	}
	if len(recs) > window {
		recs = recs[len(recs)-window:]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### 锁的自我回收（最近 %d 次）\n", len(recs))
	for _, r := range recs {
		holder := "持有人没留下 pid"
		if r.PID > 0 {
			holder = fmt.Sprintf("pid %d", r.PID)
		}
		taken := stampOf(r.TakenAt)
		fmt.Fprintf(&b, "- %s 收回（%s 起，卡了 %s，%s）—— 这期间每个 tick 都在门外，日志里一行行写着「正在运行」\n",
			stampOf(r.RecoveredAt), taken, spokenAge(r.AgeSeconds), holder)
	}
	return b.String()
}

// stampOf turns 2026-12-31T03:55:46+08:00 into 12-31 03:55 — inside a ledger of
// days the year is noise.
func stampOf(at string) string {
	if len(at) >= 16 {
		return at[5:10] + " " + at[11:16]
	}
	return at
}

// spokenAge renders seconds the way a person would say them.
func spokenAge(sec float64) string {
	d := time.Duration(sec * float64(time.Second))
	if d >= time.Hour {
		return fmt.Sprintf("%d 小时 %d 分钟", int(d.Hours()), int(d.Minutes())%60)
	}
	if d >= time.Minute {
		return fmt.Sprintf("%d 分钟", int(d.Minutes()))
	}
	return fmt.Sprintf("%d 秒", int(d.Seconds()))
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
