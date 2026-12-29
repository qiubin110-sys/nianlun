// Package report renders history back out. Read-only by design: nothing here
// mutates evidence.
package report

import (
	"fmt"
	"strings"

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

// Claims renders the museum of errors, with overdue claims called out.
func Claims(claims []store.Claim, f Filter) string {
	var b strings.Builder
	pending, right, wrong := 0, 0, 0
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
		}
	}
	fmt.Fprintf(&b, "待判 %d · 判对 %d · 判错 %d\n\n", pending, right, wrong)
	for _, c := range claims {
		if !f.match(c.At, "") {
			continue
		}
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
		}
		b.WriteString("\n")
	}
	if pending+right+wrong == 0 {
		return "（还没有记录过判断）\n"
	}
	return b.String()
}
