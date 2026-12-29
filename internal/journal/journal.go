// Package journal renders the human-readable day files.
//
// The markdown is a *view*: the "看到什么" and "证据" sections are derived from
// data/events.jsonl and data/*/snapshots, and `nianlun render` rebuilds them at
// any time. The three judgement sections are the only hand-written part, and a
// rebuild preserves them verbatim. Keeping that direction one-way is what lets
// the event log be the only source of truth.
package journal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Sections are fixed so that ten years of files stay greppable.
const (
	SecSaw      = "看到什么"
	SecJudge    = "我怎么判断"
	SecWhy      = "我为什么这么判断"
	SecExpect   = "我预期什么"
	SecEvidence = "证据"
)

var order = []string{SecSaw, SecJudge, SecWhy, SecExpect, SecEvidence}

// skeletOn builds an empty day file.
func skeleton(t time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", t.Format("2006-01-02 Monday"))
	for _, s := range order {
		fmt.Fprintf(&b, "\n## %s\n", s)
	}
	b.WriteString("\n")
	return b.String()
}

// Ensure creates the day file with its empty skeleton if missing.
func Ensure(path string, t time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte(skeleton(t)), 0o644)
}

// Append adds one line at the end of a section, keeping chronological order.
//
// Appending to the section (rather than right under its heading) matters: a day
// file is read top-down, and a reversed list of observations is worse than no
// list at all.
func Append(path, section, line string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(b)
	needle := "\n## " + section + "\n"
	idx := strings.Index(text, needle)
	if idx < 0 {
		text = strings.TrimRight(text, "\n") + "\n" + needle + "\n"
		idx = strings.Index(text, needle)
	}
	start := idx + len(needle)
	end := len(text)
	if rel := strings.Index(text[start:], "\n## "); rel >= 0 {
		end = start + rel
	}
	body := strings.TrimRight(text[start:end], "\n")
	var newBody string
	if body == "" {
		newBody = "\n" + line + "\n"
	} else {
		newBody = body + "\n" + line + "\n"
	}
	newText := text[:start] + newBody + text[end:]
	if !strings.HasSuffix(newText, "\n") {
		newText += "\n"
	}
	return os.WriteFile(path, []byte(newText), 0o644)
}

// Render rebuilds a day file from the event log, preserving the three
// hand-written judgement sections. saw is a pre-formatted bullet list.
func Render(path string, t time.Time, saw []string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	judge := sectionOf(path, SecJudge)
	why := sectionOf(path, SecWhy)
	expect := sectionOf(path, SecExpect)

	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", t.Format("2006-01-02 Monday"))
	fmt.Fprintf(&b, "\n## %s\n", SecSaw)
	for _, l := range saw {
		b.WriteString("\n" + l)
	}
	if len(saw) == 0 {
		b.WriteString("\n（这一天没有记录到变化）")
	}
	fmt.Fprintf(&b, "\n\n## %s\n%s", SecJudge, judge)
	fmt.Fprintf(&b, "\n## %s\n%s", SecWhy, why)
	fmt.Fprintf(&b, "\n## %s\n%s", SecExpect, expect)
	fmt.Fprintf(&b, "\n## %s\n", SecEvidence)
	b.WriteString("\n证据原件在 `data/objects/<name>/snapshots/`，文件名就是采集时刻。")
	b.WriteString("\n这个文件是视图：删掉它，用 `nianlun render --date` 可以重建「看到什么」与「证据」两节。\n")
	// Hand-written evidence lines (anything that is not the two sentences above)
	// survive a rebuild: those are references a machine cannot regenerate.
	for _, l := range handWritten(sectionOf(path, SecEvidence)) {
		b.WriteString("\n" + l)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// Header is written once per object, the first time it is ever observed.
func Header(path, object, note string, t time.Time) error {
	line := fmt.Sprintf("- `%s` 开始观察（%s）", object, t.Format("2006-01-02 15:04"))
	if strings.TrimSpace(note) != "" {
		line += "：" + note
	}
	return Append(path, SecSaw, line)
}

// handWritten keeps the bullet lines a human put in the evidence section and
// drops the generated boilerplate, so a rebuild never eats a real reference.
func handWritten(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "证据原件在") || strings.HasPrefix(t, "这个文件是视图") {
			continue
		}
		out = append(out, t)
	}
	return out
}

// sectionOf extracts one section's body (trimmed) from an existing day file,
// returning "\n" (an empty body) when the file or section is absent.
func sectionOf(path, section string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "\n"
	}
	text := string(b)
	needle := "\n## " + section + "\n"
	idx := strings.Index(text, needle)
	if idx < 0 {
		return "\n"
	}
	start := idx + len(needle)
	end := len(text)
	if rel := strings.Index(text[start:], "\n## "); rel >= 0 {
		end = start + rel
	}
	body := strings.Trim(text[start:end], "\n")
	if body == "" {
		return "\n"
	}
	return "\n" + body + "\n"
}
