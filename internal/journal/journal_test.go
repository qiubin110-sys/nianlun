package journal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newDay(t *testing.T) (string, time.Time) {
	t.Helper()
	dir := t.TempDir()
	day := time.Date(2026, 12, 30, 9, 0, 0, 0, time.Local)
	path := filepath.Join(dir, "2026-12-30.md")
	if err := Ensure(path, day); err != nil {
		t.Fatal(err)
	}
	return path, day
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEnsureCreatesFixedSections(t *testing.T) {
	path, _ := newDay(t)
	body := read(t, path)
	for _, s := range order {
		if !strings.Contains(body, "## "+s) {
			t.Errorf("section %q missing from skeleton", s)
		}
	}
}

func TestAppendGoesIntoTheRightSection(t *testing.T) {
	path, _ := newDay(t)
	if err := Append(path, SecJudge, "- 判断甲"); err != nil {
		t.Fatal(err)
	}
	if got := sectionOf(path, SecJudge); !strings.Contains(got, "判断甲") {
		t.Errorf("line did not land in its section: %q", got)
	}
	if got := sectionOf(path, SecWhy); strings.Contains(got, "判断甲") {
		t.Errorf("line leaked into another section: %q", got)
	}
}

// The view must be disposable: deleting a day file and rebuilding it may only
// lose what was never written down, never what a human typed.
func TestRenderKeepsHandWrittenParts(t *testing.T) {
	path, day := newDay(t)

	if err := Append(path, SecJudge, "- 判断乙"); err != nil {
		t.Fatal(err)
	}
	if err := Append(path, SecWhy, "因为丙。"); err != nil {
		t.Fatal(err)
	}
	if err := Append(path, SecExpect, "- 预期 30 天内丁"); err != nil {
		t.Fatal(err)
	}
	// A hand-typed evidence line, the kind a machine cannot regenerate.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n- 引擎首次提交 `3e3f92d`\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()

	saw := []string{
		"- ＋ 09:00 `a` 首次观察，26 行",
		"-    09:00 `b` 新增 1 行，自第 2 行起｜x",
	}
	if err := Render(path, day, saw); err != nil {
		t.Fatal(err)
	}

	body := read(t, path)
	for _, want := range []string{"判断乙", "因为丙。", "预期 30 天内丁", "3e3f92d", "`a` 首次观察"} {
		if !strings.Contains(body, want) {
			t.Errorf("rebuild lost %q", want)
		}
	}

	// Order in the file must follow the order of the events, not reverse.
	if strings.Index(body, "`a` 首次观察") > strings.Index(body, "`b` 新增 1 行") {
		t.Error("saw section came back in reverse order")
	}
}

// Rebuilding twice must be a no-op. Otherwise render is not safe to run.
func TestRenderIsIdempotent(t *testing.T) {
	path, day := newDay(t)
	if err := Append(path, SecJudge, "- 判断戊"); err != nil {
		t.Fatal(err)
	}
	saw := []string{"- ＋ 09:00 `a` 首次观察，26 行"}

	if err := Render(path, day, saw); err != nil {
		t.Fatal(err)
	}
	first := read(t, path)
	if err := Render(path, day, saw); err != nil {
		t.Fatal(err)
	}
	if second := read(t, path); first != second {
		t.Errorf("render is not idempotent:\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
}

func TestHandWrittenDropsBoilerplate(t *testing.T) {
	body := "证据原件在 `x`\n这个文件是视图：y\n- 真证据\n\n"
	got := handWritten(body)
	if len(got) != 1 || got[0] != "- 真证据" {
		t.Errorf("handWritten = %#v", got)
	}
}

func TestSectionOfStopsAtNextHeading(t *testing.T) {
	path, _ := newDay(t)
	if err := Append(path, SecJudge, "- 判断己"); err != nil {
		t.Fatal(err)
	}
	body := sectionOf(path, SecJudge)
	if strings.Contains(body, SecWhy) {
		t.Errorf("sectionOf ran past its heading: %q", body)
	}
}
