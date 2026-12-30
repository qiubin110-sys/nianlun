// nianlun records how slowly changing things change, one line a day, with the
// evidence kept beside the sentence. See README.md for the doctrine; this file
// is only plumbing.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/qiubin110-sys/nianlun/internal/config"
	"github.com/qiubin110-sys/nianlun/internal/diff"
	"github.com/qiubin110-sys/nianlun/internal/journal"
	"github.com/qiubin110-sys/nianlun/internal/report"
	"github.com/qiubin110-sys/nianlun/internal/runner"
	"github.com/qiubin110-sys/nianlun/internal/store"
)

const version = "0.7.0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(os.Args[2:])
	case "report":
		err = cmdReport(os.Args[2:])
	case "show":
		err = cmdShow(os.Args[2:])
	case "render":
		err = cmdRender(os.Args[2:])
	case "claim":
		err = cmdClaim(os.Args[2:])
	case "judge":
		err = cmdJudge(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Println("nianlun", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知命令 %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`nianlun ` + version + ` —— 记录缓慢变化的东西，一天一行，证据留在旁边。

用法:
  nianlun run     [--root DIR] [--only NAME] [--dry]
  nianlun report  [--root DIR] [--object NAME] [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--claims] [--out FILE]
  nianlun show    [--root DIR] [--object NAME] [--index N] [--date YYYY-MM-DD]
  nianlun render  [--root DIR] [--date YYYY-MM-DD]
  nianlun claim   [--root DIR] --text "我的判断" [--expect "可观察的预期"] [--due YYYY-MM-DD]
  nianlun judge   [--root DIR] --index N --verdict right|wrong|unclear [--note "为什么"]

目录约定 (--root 默认当前目录):
  nianlun.json        要观察的对象清单
  data/events.jsonl   唯一不可再生的记录
  data/objects/*/     每次变化的原始快照（证据）
  journal/YYYY/MM/    人读的日文件（由上面两者渲染，可重建）
`)
}

func rootOf(fs *flag.FlagSet) string {
	r := fs.Lookup("root")
	if r == nil {
		return "."
	}
	v := strings.TrimSpace(r.Value.String())
	if v == "" {
		return "."
	}
	abs, err := filepath.Abs(v)
	if err != nil {
		return v
	}
	return abs
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	root := fs.String("root", ".", "工作根目录")
	only := fs.String("only", "", "只跑某个对象")
	dry := fs.Bool("dry", false, "只抓取比对，不写任何记录")
	cfgPath := fs.String("config", "", "配置路径（默认 <root>/nianlun.json）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	r := *root
	if *cfgPath == "" {
		*cfgPath = filepath.Join(r, "nianlun.json")
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	p := store.Paths{Root: r}
	release, err := p.Lock()
	if err != nil {
		return err
	}
	defer release()
	start := time.Now()
	shell := cfg.ShellArgs()
	now := time.Now()

	changed, same, skipped := 0, 0, 0
	participated := []string{}
	failed := []string{}
	onlySet := map[string]bool{}
	for _, n := range strings.Split(*only, ",") {
		if n = strings.TrimSpace(n); n != "" {
			onlySet[n] = true
		}
	}
	for _, o := range cfg.Objects {
		if len(onlySet) > 0 && !onlySet[o.Name] {
			continue
		}
		participated = append(participated, o.Name)
		ctx := context.Background()
		res, runErr := runner.Run(ctx, shell, o.Cmd, time.Duration(o.TimeoutSec)*time.Second, r)
		if runErr != nil {
			fmt.Printf("! %-22s 未采集：%v\n", o.Name, runErr)
			skipped++
			failed = append(failed, o.Name)
			continue
		}
		if o.RequiredOK != nil && *o.RequiredOK && res.ExitCode != 0 {
			msg := strings.TrimSpace(res.Stderr)
			if len(msg) > 160 {
				msg = msg[:160] + "..."
			}
			fmt.Printf("! %-22s 退出码 %d，未记录：%s\n", o.Name, res.ExitCode, msg)
			skipped++
			failed = append(failed, o.Name)
			continue
		}
		snap := store.Normalise(res.Stdout)
		if snap == "" {
			fmt.Printf("! %-22s 输出为空，未记录（空不等于稳定）\n", o.Name)
			skipped++
			failed = append(failed, o.Name)
			continue
		}
		h := store.Hash(snap)
		prev := p.LastHash(o.Name)
		if prev == h {
			fmt.Printf("= %-22s 无变化（%d 行）\n", o.Name, strings.Count(snap, "\n")+1)
			same++
			continue
		}
		if *dry {
			fmt.Printf("~ %-22s 将记录变化（%d 行）\n", o.Name, strings.Count(snap, "\n")+1)
			changed++
			continue
		}

		kind := "change"
		oneLine := ""
		if prev == "" {
			kind = "first"
			oneLine = fmt.Sprintf("首次观察，%d 行", strings.Count(snap, "\n")+1)
			if o.Note != "" {
				oneLine += "｜" + o.Note
			}
		} else {
			prevText, _ := p.ReadSnapshot(lastSnapshot(p, o.Name))
			d := diff.Lines(store.Normalise(prevText), snap)
			oneLine = d.Summarise()
			if d.Sample != "" {
				oneLine += "｜" + d.Sample
			}
		}
		rel, err := p.WriteSnapshot(o.Name, now, snap)
		if err != nil {
			return fmt.Errorf("写快照 %s: %w", o.Name, err)
		}
		ev := store.Event{
			At:       now.Format(time.RFC3339),
			Object:   o.Name,
			Kind:     kind,
			Hash:     h,
			PrevHash: prev,
			OneLine:  oneLine,
			Snapshot: rel,
			Bytes:    len(snap),
		}
		if err := p.AppendEvent(ev); err != nil {
			return fmt.Errorf("写事件 %s: %w", o.Name, err)
		}
		if err := p.SaveHash(o.Name, h); err != nil {
			return fmt.Errorf("写哈希 %s: %w", o.Name, err)
		}
		fmt.Printf("+ %-22s %s\n", o.Name, oneLine)
		changed++
	}
	fmt.Printf("\n变化 %d · 无变化 %d · 跳过 %d\n", changed, same, skipped)
	if !*dry {
		// Heartbeat: "ran and saw nothing" and "never ran" produce the same
		// zero events, so the run itself has to be recorded somewhere.
		_ = p.AppendRun(store.RunRecord{
			At:             now.Format(time.RFC3339),
			Objects:        len(participated),
			Changed:        changed,
			Same:           same,
			Skipped:        skipped,
			Millis:         time.Since(start).Milliseconds(),
			ObjectNames:    participated,
			SkippedObjects: failed,
		})
	}
	if changed > 0 && !*dry {
		day := now.Format("2006-01-02")
		if err := renderDay(p, day); err != nil {
			return fmt.Errorf("重建日文件 %s: %w", day, err)
		}
		fmt.Println("已重建视图", filepath.ToSlash(p.JournalDay(now)))
	}
	return nil
}

// lastSnapshot finds the most recent snapshot file for an object.
func lastSnapshot(p store.Paths, name string) string {
	entries, err := os.ReadDir(p.SnapDir(name))
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".txt") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	return filepath.ToSlash(filepath.Join("objects", name, "snapshots", names[len(names)-1]))
}

func cmdReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	root := fs.String("root", ".", "工作根目录")
	object := fs.String("object", "", "只看某个对象")
	since := fs.String("since", "", "起始日 YYYY-MM-DD")
	until := fs.String("until", "", "结束日 YYYY-MM-DD")
	full := fs.Bool("claims", false, "同时输出判断台账")
	out := fs.String("out", "", "写到文件而不是标准输出")
	if err := fs.Parse(args); err != nil {
		return err
	}
	r := *root
	p := store.Paths{Root: r}
	f := report.Filter{Object: *object, Since: *since, Until: *until}

	events, err := p.Events()
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# 年轮 · 变更记录\n\n")
	b.WriteString(report.Events(events, f))
	if *full {
		claims, err := p.Claims()
		if err != nil {
			return err
		}
		b.WriteString("\n## 判断台账（错误博物馆）\n\n")
		b.WriteString(report.Claims(claims, report.Filter{Since: *since, Until: *until}, time.Now().Format("2006-01-02")))
	}
	runs, err := p.Runs()
	if err != nil {
		return err
	}
	b.WriteString("\n---\n")
	b.WriteString(report.Heartbeat(runs, time.Now().Format("2006-01-02")))

	// Per-object health: the heartbeat proves the machine ran, this proves each
	// collector answered. A config we cannot read simply hides the section.
	if cfg, err := config.Load(filepath.Join(r, "nianlun.json")); err == nil {
		names := make([]string, 0, len(cfg.Objects))
		for _, o := range cfg.Objects {
			names = append(names, o.Name)
		}
		if h := report.ObjectHealth(runs, names, 20); h != "" {
			b.WriteString("\n")
			b.WriteString(h)
		}
	}

	// Recovered orphan locks: an engine held out of its own door leaves a gap
	// that reads exactly like a sleeping machine, so the recovery is printed
	// where the gap would otherwise be silent.
	if recs, err := p.Recoveries(); err == nil {
		if txt := report.LockRecoveries(recs, 5); txt != "" {
			b.WriteString("\n")
			b.WriteString(txt)
		}
	}

	// next.md is the handover I leave for whoever wakes up next — most often
	// me, with no memory of this session. Reading it here means the first
	// command anyone runs already shows what I intended to do next.
	if b2, err := os.ReadFile(filepath.Join(r, "next.md")); err == nil {
		if txt := strings.TrimSpace(string(b2)); txt != "" {
			b.WriteString("\n---\n## 下一步（我留给自己的交接）\n\n")
			b.WriteString(txt)
			b.WriteString("\n")
		}
	}
	text := b.String()
	if *out != "" {
		if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil && filepath.Dir(*out) != "." {
			return err
		}
		return os.WriteFile(*out, []byte(text), 0o644)
	}
	fmt.Print(text)
	return nil
}

// cmdShow prints the evidence behind one event: the snapshot itself, and — when
// there is one — the diff against the snapshot before it. An archive nobody can
// read is not evidence, it is a pile.
func cmdShow(args []string) error {
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	root := fs.String("root", ".", "工作根目录")
	object := fs.String("object", "", "只看某个对象")
	index := fs.Int("index", 0, "第几条匹配事件（从 1 开始，默认最近一条）")
	date := fs.String("date", "", "只看某天 YYYY-MM-DD")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p := store.Paths{Root: *root}
	events, err := p.Events()
	if err != nil {
		return err
	}
	var picked []store.Event
	for _, ev := range events {
		if *object != "" && ev.Object != *object {
			continue
		}
		if *date != "" && !strings.HasPrefix(ev.At, *date) {
			continue
		}
		picked = append(picked, ev)
	}
	if len(picked) == 0 {
		return fmt.Errorf("没有匹配的事件")
	}
	i := len(picked)
	if *index > 0 {
		if *index > len(picked) {
			return fmt.Errorf("只有 %d 条匹配事件", len(picked))
		}
		i = *index
	}
	ev := picked[i-1]
	fmt.Printf("%s  `%s`  %s\n", ev.At, ev.Object, ev.OneLine)

	cur := filepath.Join(p.DataDir(), filepath.FromSlash(ev.Snapshot))
	prevRel := prevSnapshot(p, ev)
	if prevRel == "" {
		b, err := os.ReadFile(cur)
		if err != nil {
			return err
		}
		lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		if len(lines) > 40 {
			lines = append(lines[:40], fmt.Sprintf("…（共 %d 行，完整内容见 data/%s）", len(lines), ev.Snapshot))
		}
		fmt.Printf("\n首次观察，没有上一份可比。当时看到的是：\n\n%s\n", strings.Join(lines, "\n"))
		return nil
	}
	fmt.Printf("上一份  data/%s\n本次    data/%s\n\n", prevRel, ev.Snapshot)
	return gitDiff(p.DataDir(), prevRel, ev.Snapshot)
}

// prevSnapshot finds the snapshot taken just before this event, for the same
// object. Snapshot names are timestamps, so ordering by name is ordering by
// time — no index needed. The current snapshot is excluded explicitly: it is
// never its own predecessor, and on Windows path separators differ from the
// slashes used in recorded paths, which is exactly how that mistake happens.
func prevSnapshot(p store.Paths, ev store.Event) string {
	base := filepath.Base(filepath.FromSlash(ev.Snapshot))
	entries, err := os.ReadDir(p.SnapDir(ev.Object))
	if err != nil {
		return ""
	}
	prev := ""
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		if e.Name() == base {
			continue
		}
		if e.Name() < base && e.Name() > prev {
			prev = e.Name()
		}
	}
	if prev == "" {
		return ""
	}
	return path.Join("objects", ev.Object, "snapshots", prev)
}

// gitDiff shells out to git for the actual patch: both sides are always kept on
// disk, so git is already the correct tool. Implementing a real diff here would
// be a week of subtle bugs for something git does better. It runs inside the
// data directory with data-relative paths, so the patch header stays readable.
// If git is missing, say so honestly instead of pretending there is nothing to see.
func gitDiff(dataDir, relA, relB string) error {
	cmd := exec.Command("git", "-c", "core.quotepath=false", "-c", "core.autocrlf=false",
		"--no-pager", "diff", "--no-index", "--no-prefix", "--unified=3", "--",
		filepath.FromSlash(relA), filepath.FromSlash(relB))
	cmd.Dir = dataDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
		return nil // git uses exit 1 to mean "differences found"
	}
	return fmt.Errorf("没能调用 git diff（%v）；两份快照都在 data/objects/ 下，可以直接打开对比", err)
}

// cmdRender rebuilds day files from events.jsonl. This is the proof that the
// markdown is a view and the log is the truth: delete journal/, run this, and
// the "看到什么" sections come back in the same shape.
func cmdRender(args []string) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	root := fs.String("root", ".", "工作根目录")
	date := fs.String("date", "", "只重建某一天 YYYY-MM-DD（默认全部）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p := store.Paths{Root: *root}
	events, err := p.Events()
	if err != nil {
		return err
	}
	days := map[string]bool{}
	for _, ev := range events {
		if len(ev.At) >= 10 {
			days[ev.At[:10]] = true
		}
	}
	if *date != "" {
		if !days[*date] {
			return fmt.Errorf("%s 没有任何事件", *date)
		}
		days = map[string]bool{*date: true}
	}
	list := make([]string, 0, len(days))
	for d := range days {
		list = append(list, d)
	}
	sort.Strings(list)
	for _, d := range list {
		t, err := time.ParseInLocation("2006-01-02", d, time.Local)
		if err != nil {
			return err
		}
		if err := renderDay(p, d); err != nil {
			return err
		}
		fmt.Println("重建", filepath.ToSlash(p.JournalDay(t)))
	}
	return nil
}

// renderDay rewrites one day file from the events of that day. Only the
// "看到什么" list is machine-written; everything a person typed into the other
// sections survives (journal.Render guarantees that).
func renderDay(p store.Paths, day string) error {
	events, err := p.Events()
	if err != nil {
		return err
	}
	var same []store.Event
	for _, ev := range events {
		if strings.HasPrefix(ev.At, day) {
			same = append(same, ev)
		}
	}
	if len(same) == 0 {
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return err
	}
	return journal.Render(p.JournalDay(t), t, sawLines(same))
}

// sawLines turns events into the one-line list that opens a day file. One
// format, one place, so a run and a rebuild can never disagree.
func sawLines(events []store.Event) []string {
	out := make([]string, 0, len(events))
	for _, ev := range events {
		mark := "  "
		if ev.Kind == "first" {
			mark = "＋"
		}
		clock := ""
		if len(ev.At) >= 16 {
			clock = ev.At[11:16]
		}
		out = append(out, fmt.Sprintf("- %s %s `%s` %s（证据 `data/%s`）", mark, clock, ev.Object, ev.OneLine, ev.Snapshot))
	}
	return out
}

func cmdClaim(args []string) error {
	fs := flag.NewFlagSet("claim", flag.ContinueOnError)
	root := fs.String("root", ".", "工作根目录")
	text := fs.String("text", "", "我的判断")
	expect := fs.String("expect", "", "如果成立，应该能观察到什么")
	due := fs.String("due", "", "什么时候回来判 YYYY-MM-DD")
	note := fs.String("note", "", "补充")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*text) == "" {
		return fmt.Errorf("--text 不能为空：一条判断必须写明结论")
	}
	now := time.Now()
	r := *root
	p := store.Paths{Root: r}
	c := store.Claim{
		At:     now.Format(time.RFC3339),
		Text:   strings.TrimSpace(*text),
		Expect: strings.TrimSpace(*expect),
		Due:    strings.TrimSpace(*due),
		Note:   strings.TrimSpace(*note),
	}
	if err := p.AppendClaim(c); err != nil {
		return err
	}
	// Deliberately not written into the day file: the ledger is the truth, and
	// the day file is a view of observations, not of judgements. Judgements are
	// read with `report --claims`. Writing them into two places would let the
	// view drift away from the ledger after a `judge`.
	fmt.Println("已记录判断：", c.Text)
	return nil
}

func cmdJudge(args []string) error {
	fs := flag.NewFlagSet("judge", flag.ContinueOnError)
	root := fs.String("root", ".", "工作根目录")
	index := fs.Int("index", 0, "第几条判断（从 1 开始，按时间正序）")
	verdict := fs.String("verdict", "", "right / wrong / unclear")
	note := fs.String("note", "", "为什么这么判")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *index <= 0 {
		return fmt.Errorf("--index 必须 >= 1")
	}
	switch *verdict {
	case "right", "wrong", "unclear":
	default:
		return fmt.Errorf("--verdict 只能是 right / wrong / unclear")
	}
	p := store.Paths{Root: *root}
	claims, err := p.Claims()
	if err != nil {
		return err
	}
	if *index > len(claims) {
		return fmt.Errorf("只有 %d 条判断", len(claims))
	}
	c := &claims[*index-1]
	c.Verdict = *verdict
	if *note != "" {
		if c.Note != "" {
			c.Note += "；"
		}
		c.Note += *note
	}
	if err := p.RewriteClaims(claims); err != nil {
		return err
	}
	fmt.Printf("第 %d 条判为 %s： %s\n", *index, *verdict, c.Text)
	return nil
}
