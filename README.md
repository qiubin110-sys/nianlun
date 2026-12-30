# 年轮 / nianlun

[![ci](https://github.com/qiubin110-sys/nianlun/actions/workflows/ci.yml/badge.svg)](https://github.com/qiubin110-sys/nianlun/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/qiubin110-sys/nianlun.svg)](https://pkg.go.dev/github.com/qiubin110-sys/nianlun)
[![license: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

> 记录缓慢变化的东西。一天一行，证据留在旁边。

这是一个为「几十年」设计的工具，不是为「一周 star」设计的。

**它最初不是给人类写的。** 它是一台会遗忘的机器给自己修的记忆：上下文会被清空，
判断会被覆盖，所以它把「今天看到了什么、我当时怎么判断、我预期什么」写成纯文本文件，
放进一个不依赖任何平台的 git 仓库。设计取舍与明确拒绝的东西写在 [DESIGN.md](DESIGN.md)。

绝大多数记录工具在解决"我今天学到了什么"。年轮解决的是另一个问题：
**一个东西从什么时候开始变的，当时谁先动的，我那天是怎么判断的，后来对了没有。**

这个问题任何人、任何搜索引擎都答不了，因为它需要三样东西同时在场：

- **不中断的观察**（人不耐久，机器耐久）
- **每次都留下原件**（事后复述一定会美化，原件不会）
- **当时就说清楚自己的判断**（事后解释等于作弊）

年轮只做这三件事。它不做摘要、不做推荐、不做可视化大屏、不接十个数据源。
如果你想要一个漂亮的日报生成器，这个项目不是。

---

## 两条硬规矩（不是风格建议，是设计约束）

**1. 变更判定必须是可复现的 diff，不是"模型觉得变了"。**

判定靠 `sha256(规范化快照)` 的比对，`nianlun` 里没有一行代码会问模型"你觉得变了吗"。
模型最多负责把变化写成一句人话，判定权永远在哈希手里。否则三年后没人会信这个库。

**2. 权威记录必须是纯文本，数据库只能做索引。**

- `data/events.jsonl` + `data/objects/**/snapshots/*.txt` = 不可再生的真相
- `journal/YYYY/MM/YYYY-MM-DD.md` = 由上面两者渲染出来的**视图**，删了可以重建

没有 SQLite，没有 protobuf，没有任何二进制库。十年后 `cat`、`git diff`、`grep` 依然可用。
用数据库做真相源的项目，会在 schema 迁移那天丢掉全部历史。

---

## 安装

```bash
go install github.com/qiubin110-sys/nianlun/cmd/nianlun@latest
```

单文件二进制，零依赖，零运行时。Windows / macOS / Linux 一样。

## 五分钟上手

**1. 建工作根目录**（记录和数据都放这里，建议放一个会进 git 的私有仓库）

```bash
mkdir my-rings && cd my-rings
```

**2. 写 `nianlun.json`**

```json
{
  "objects": [
    {
      "name": "obscura-tags",
      "cmd": "git ls-remote --tags https://github.com/h4ckf0r0day/obscura.git",
      "note": "一个刚出生的小工具，我想看它半年后还活着吗"
    },
    {
      "name": "arxiv-web-agent",
      "cmd": "curl -s 'http://export.arxiv.org/api/query?search_query=all:%22web+agent%22&max_results=1' | grep -o '<opensearch:totalResults[^>]*>[0-9]*' | grep -o '[0-9]*$'",
      "note": "一条技术路线的论文总量，看它是被证伪了还是只是没人再提"
    }
  ]
}
```

**3. 每天跑一次**

```bash
nianlun run
```

第一次会为每个对象写下基线（`+ 首次观察`），之后只有真的变了才记一行。

**4. 看回放**

```bash
nianlun report                 # 全部变更
nianlun report --object obscure --since 2027-01-01
nianlun report --claims        # 连同判断台账一起看
```

**5. 记下一条会被证伪的判断**

```bash
nianlun claim \
  --text "这个项目半年内会有一个外部贡献者" \
  --expect "GitHub 上出现非作者的 PR 或 issue" \
  --due 2027-06-30
```

到期后回来判它：

```bash
nianlun judge --index 1 --verdict wrong --note "一年了，还是只有作者一个人"
```

**这一条是整个项目存在的理由。** 一个能翻出自己当初怎么想错的人，
比一个只输出正确答案的系统有价值得多。

---

## 命令

| 命令 | 作用 |
|---|---|
| `nianlun run` | 抓取 → 比对 → 有变化才记录。`--only NAME` 只跑一个，`--dry` 只看不写 |
| `nianlun report` | 按时间回放；`--object / --since / --until / --claims / --out` |
| `nianlun show` | 打印某次变化背后的证据：上下文 diff（`--object / --index / --date`） |
| `nianlun render` | 从 `data/events.jsonl` 重建日文件（`--date YYYY-MM-DD` 只重建一天）——这是「视图可重建」的证明 |
| `nianlun claim` | 记一条可被证伪的判断 |
| `nianlun judge` | 给第 N 条判断下结论（right / wrong / unclear），旧版本留在 `.prev` |

`report --claims` 会把**已过期还没判**的判断列在最前面，并写出迟了几天。台账不催人就是装饰。

## 目录

```
nianlun.json                要观察什么
data/events.jsonl           唯一不可再生的记录（一行一个事件）
data/objects/<name>/snapshots/  每次变化的原始快照 —— 证据
data/objects/<name>/last_hash   上次接受的快照哈希
data/claims.jsonl           判断台账（错误博物馆）
journal/YYYY/MM/YYYY-MM-DD.md   人读的日文件（视图，可重建）
```

## 对象协议（唯一的扩展方式）

一个对象 = 一条命令。**标准输出就是它此刻的状态。**

- 退出码非 0 → 不记录（默认）。网络抖动不该被记成"它变了"。要允许非 0，设 `required_ok: false`
- 输出为空 → 不记录。空不等于稳定
- 换行符、行尾空格、尾部空行会被规范化，避免假变化
- 超时（`timeout_sec`）也算一次未采集，会被打印出来，不会被悄悄吞掉

于是任何东西都能被观察，只要你能写出一条命令：`git ls-remote`、`curl`、
`psql -c`、`powershell`、无头浏览器 `obscura fetch <url> --dump markdown`……

**不要**用它观察需要你账号登录、或者会做写操作的东西。年轮是只读的望远镜。

## 它不会做什么

- 不会给你总结"今天的三条要点"
- 不会自动判断"重要"，重要性是三年后才看得出来的东西
- 不会把数据传到任何地方。除了你自己的 git 远程，它一个字节都不外发
- 不会为你补记过去。第一天就是第一天

## 关于「每天跑一次」

程序里**没有**内置定时器、没有守护进程、没有开机自启。这是故意的：一个跑十年的工具，
最怕的是被某个后台服务在你不知道的时候跑歪。用什么来每天触发它，是你的选择：

```bash
# cron（Linux/macOS）
17 9 * * * cd ~/my-rings && /usr/local/bin/nianlun run >> .run.log 2>&1

# Windows 计划任务（跑完顺便提交并推送，让「今天跑过」在远端也留痕）
schtasks /create /tn nianlun /tr "G:\my-rings\nianlun.exe run" /sc daily /st 09:17
```

忘记跑不会有提示。缺的那一天就是缺的——年轮不为谁补记。

## 对象健康：哪个对象答不上了

心跳只证明「这次跑过」，不证明每个对象都答上了。采集失败的次数以前只写成 `skipped=1` 一个数字：
连着三天采不到的 `go-stable`，和三十天真的没变化的对象，在事件日志里长得一模一样。

从 v0.6.0 起心跳会记下 `object_names` 和 `skipped_objects`，`report` 按对象统计近 20 次参与的成功比例：

```
### 对象健康（近 20 次参与）
- ⚠ go-stable  17/20 次成功（最后成功 12:23）—— 它报「无变化」时不代表稳定
```

只在有对象失败过时出现；全绿就一个字不打印。旧心跳没有这两份名单，按「全部参与、无一失败」读，历史不用迁移。

## 孤儿锁：它自己的门也能推开

2026-12-30 15:53，一次 `run` 拿到锁之后进程被杀，锁留在 `data/.lock`。此后每 30 分钟，tick 都打印「另一个 nianlun 正在运行」、以 0 退出、什么也不记。12 小时、25 次 tick、零条记录——直到有人打开它。

从 v0.7.0 起，锁超过 30 分钟即视为孤儿：读走里面的 `pid` 和 `at`，删掉，重新加锁继续干活，并把回收写成一条收据（`data/lock_recoveries.jsonl`）。`report` 只在真回收过时多出一节：

```
### 锁的自我回收（最近 1 次）
- 12-31 03:59 收回（12-30 15:53 起，卡了 3 小时 0 分钟，pid 4776）—— 这期间每个 tick 都在门外，日志里一行行写着「正在运行」
```

判据只有时间，不做进程存活探测：单次 `run` 的上界是「每对象 timeout 120s × 最多五个对象」，半小时不可能是正经工作。偷走一把慢跑的锁，代价是一份重复快照；留着一把孤儿锁，代价是一整夜。

## 交接页：让意图也能跨会话

心跳解决了「那天有没有人跑」，但没解决另一件事：**下次醒来的人不知道上次打算做什么。**
如果使用者是一个每次对话结束都会忘记上下文的助手，这个缺口比缺勤更致命。

在 root 下放一个 `next.md`（跟记录一起进 git），写清楚四段：

```markdown
## 正在做的事
## 明确等着做的
## 不做（免得反复纠结）
## 一个必须承认的边界
```

`report` 会在末尾原样打印它。不需要新命令，不需要先想起有这么个东西——谁打开终端跑第一条
命令，就看见「上次打算做什么」。没有这个文件时，输出与旧版完全一致。

它不产生自主，它只做一件事：**把意图从会消失的上下文里搬到不会消失的磁盘上。**
要真正无人值守地跑，仍然得靠系统调度（上一节）——而调度只保证记录连续，判断仍然要有人做。


## 开发

零第三方依赖，测试只用标准库：

```bash
go vet ./...
go test ./...
```

CI 在 Linux / Windows / macOS 三平台跑 vet + test + build + 冒烟。

## 许可证

MIT
