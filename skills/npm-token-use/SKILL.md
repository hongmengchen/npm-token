---
name: npm-token-use
description: 检查并更新 ~/.npmrc 里的 registry token（GitLab / npmjs 私有源）。当用户说 npm 报 E401/403、token 过期、GitLab PAT 要换新、要确认 .npmrc 里哪些 token 还有效、要把新 token 一次性写到多个项目的 registry 配置时使用。包含 npm-token 的 CLI 用法、退出码、回滚方式与安全约束。
metadata:
  category: tools
---

# npm-token

`npm-token` 是这台机器上的 TUI 程序（也能当纯 CLI 用，TUI 标题栏会显示版本、有新版可按 `U` 升级）：读出 `.npmrc` 里所有
`//host/path/:_authToken=...` 条目，按 token 分组检查是否有效、什么时候过期，换新值时
先备份、原子写入、写完联网复验，新值被明确拒绝就自动还原。GitLab PAT 还能让 GitLab
自己轮换出新值（`rotate` / `refresh`），也能用 `auto` 开关把「到期前自动换」存成本机配置。除 token 行外，文件里所有 `key=value` 也能列出来看。

**agent 一律走 CLI，不要启动 TUI。** TUI 需要真终端（选条目、粘贴 token），非 TTY 里跑不起来。

## 铁律

1. **不要回显 token。** 不要把完整 token 写进回复、日志、临时文件或提交。`npm-token check`
   输出里已经是掩码（如 `glpat-…a1b2`）；自己取到的原始值只在写文件那一次用。
2. **不要提交 `.npmrc`。** 里面是本机 token；也不要把它整份打印出来。
3. **先查再改。** 先跑 `npm-token check`，确认要改哪组（host / project id）；文件里有多组
   token 时必须用 `--host` / `--project` 明确指定，别用 `--all` 一把梭。
4. **改之前自动备份，出问题按提示还原。** 写入会在旁边留 `<file>.bak.<时间戳>`；复验被拒会
   自动还原，网络问不出来时保留写入但给出 `cp <备份> <文件>` 命令——把它原样交给用户。

## 1. 看清现状

```bash
npm-token check            # 纯文本
npm-token check --json     # 给脚本/agent 解析
```

带 `--json` 的输出形如：

```json
{
  "file": "~/.npmrc",
  "tokens": [
    {
      "token": "glpat-…a1b2",
      "kind": "gitlab-pat",
      "valid": true,
      "scopes": ["api"],
      "created_at": "2026-03-31T08:00:00Z",
      "expires_in": "2027-03-31 到期（剩 498 天）",
      "hosts": ["git.example.com"],
      "entries": [
        {"file": "~/.npmrc", "registry": "https://git.example.com/api/v4/projects/123/packages/npm/", "project_id": "123", "access": "ok", "note": "项目 #123"}
      ]
    }
  ],
  "settings": [
    {"line": 1, "key": "registry", "value": "https://registry.npmjs.org/", "kind": "registry"},
    {"line": 3, "key": "//git.example.com/:username", "value": "alice", "kind": "setting"}
  ]
}
```

`settings` 是除认证行之外的所有 `key=value`（带行号）；敏感键的值已经是掩码，`${VAR}` 原样保留。

- GitLab PAT（`glpat-`）查 `/api/v4/personal_access_tokens/self`；GitLab 会把 `/-/whoami`
  302 掉，所以 `npm whoami` / `npm token list` 对 GitLab 源不可用，本工具是另一种路子。
- JWT 直接本地解 `exp`，不联网。
- 其它 registry 试 `/-/whoami`。
- `valid` 为 `null` 表示没问出来（网络/权限），不是失效。

## 1.5 只读诊断与交互登录（doctor / alerts / login）

```bash
npm-token doctor --project . --json   # 只读诊断项目私有依赖路由、glab 与 npmjs 登录态
npm-token alerts --json               # 只读输出到期告警（供 Harness Desk）
npm-token --hd-check-v2               # HD 2 脱敏 JSON 检查
npm-token --plugin-manifest           # 离线输出 Harness Terminal 插件清单
```

- `doctor` 最多验证 12 个私有包（仅向用户配置已登记的可信源发请求），退出码：`0` 正常（`ready`）、`1` 受阻（`blocked`）、`2` 待核实（`unknown`）。
- `npm-token login npmjs` 与 `npm-token login glab --host git.example.com` 仅限用户在真实交互终端自行登录，**agent 不要直接调用**。

## 2. 换新 token

```bash
# 用户直接给（推荐从 stdin，避免进 shell 历史）
printf '%s' "$NEW_TOKEN" | npm-token set-token --host git.example.com

# 或者显式传值（注意别让它进日志）
npm-token set-token --host git.example.com --token "$NEW_TOKEN"

# 按 GitLab 项目 id 精确匹配
npm-token set-token --project 123 --token "$NEW_TOKEN"
```

| 参数 | 作用 |
| --- | --- |
| `--file PATH` | 指定 npmrc（默认 `~/.npmrc`） |
| `--host HOST` | 只改该主机的条目（如 `git.example.com`） |
| `--project ID` | 只改该 GitLab 项目 id 的条目 |
| `--all` | 改文件里所有条目（多组 token 时必须显式指定） |
| `--token TOKEN` | 直接给值；写 `-` 或 stdin 是管道时从 stdin 读 |
| `--force` | 连 `${VAR}` 这种环境变量引用也改成字面值（默认跳过） |
| `--no-verify` | 写完不联网复验（离线时用） |

退出码：

| 码 | 含义 | 处理 |
| --- | --- | --- |
| `0` | 写入并复验通过（`set-token`）/ 全部有效（`check`）/ 换新成功或不需要换（`rotate`） | 报结果 |
| `1` | 有 token 失效或过期（`check`）；rotate 换完但新 token 被 GitLab 拒绝 | 看输出，建议换新值 / 看恢复文件 |
| `2` | 用法错误、网络不通、没有条目；写入被拒时会自动还原；rotate 失败（旧 token 未被撤销）；`auto on` 时有 token 不能自动换新；`refresh` 有组被跳过 | 看 stderr |

成功时 stdout 形如：

```
已写入 ~/.npmrc：3 条
备份    ~/.npmrc.bak.20261118-143118
复验    glpat-…a1b2 有效，剩 498 天
```

要点：

- `${VAR}` 条目默认跳过（改环境变量本身更合适），需要硬改才加 `--force`。
- 写入只替换 `=` 后面的值，注释、键顺序、其它配置都保留。
- 被明确拒绝（401/403）会自动还原备份；网络异常则保留写入，并给出还原命令。
- 想验证 GitLab 项目权限，用新 token 请求项目 API，不要靠 `npm whoami`。

## 3. 让 GitLab 自己换新（rotate / refresh）

用户手里没有新 token、但旧 token 还没失效且快到期时，可以让 GitLab 自己轮换：

```bash
npm-token rotate --dry-run      # 先看计划：换哪组、新到期日、影响几条
npm-token rotate                # 换，并沿用原 token 的有效期
npm-token refresh               # 剩 30 天以内才换（--if-days 改阈值），否则退出 0
```

| 参数 | 作用 |
| --- | --- |
| `--host HOST` / `--project ID` | 文件里有多组 token 时指定换哪一组 |
| `--expires-at YYYY-MM-DD` | 新 token 的到期日 |
| `--days N` | 新 token 从今天起有效 N 天（和 `--expires-at` 只能二选一） |
| `--if-days N` | 剩余天数超过 N 就不换（`refresh` 默认 30） |
| `--dry-run` | 只打印计划，不改文件（仍要联网确认 token 状态） |
| `--no-verify` | 换完不联网复验（离线时） |
| `--json` | 输出 JSON（只有掩码，不含新 token） |

要点，转告用户时一条都别省：

- **需要 `api` 或 `self_rotate` scope**，现有 PAT 一般就够，不用另给特权 token；不够会 403 并在输出里说明。
- **换完旧 token 立刻作废，不能回滚。** 别的机器、CI 变量里还有同一串值的话那边会一起断。
- **GitLab 有复用检测**：旧 token 再被使用会撤销同一家族的所有 token，包括刚换的新 token。换之前提醒用户清理别处。
- 不给 `--expires-at` / `--days` 时沿用原 token 的有效期；原 token 永不过期就不设到期。
- 新值先写进同目录 `.npm-token-recovery-*`（0600），复验通过才删；失败时输出会给出恢复文件路径，**不要自作主张删它**，也不要回滚到已死的旧 token。
- npmjs token 不能这样刷新（接口要求交互式 2FA，`bypass_2fa` token 被禁）；JWT 由签发方续期。
- 退出码：`0` 换成功 / 不需要换；`1` 换完但新 token 被 GitLab 拒绝；`2` 换新失败（旧 token 未被撤销，文件没动）/ 没指定组时有组被跳过。

## 4. 自动换新开关（auto）

用户想「以后到期前自动换」而不是每次手动 `rotate` 时用它。配置存在
`os.UserConfigDir()/npm-token/config.json`（macOS `~/Library/Application Support/npm-token/config.json`），
0600，只放开关、阈值、`.npmrc` 路径，**没有任何 token**。

```bash
npm-token auto                 # 同 auto status：开关、阈值、管的文件、每组能不能换
npm-token auto status --json   # 给脚本：enabled / if_days / file / config / tokens[].refreshable / problems
npm-token auto on              # 开启前逐组校验，有不能换的就拒绝（退出 2）
npm-token auto on --if-days 15 # 顺便改阈值（1–3650）
npm-token auto off             # 关闭；阈值和文件保留，下次 on 不用重填
```

`auto on` 的校验（不通过就整条拒绝、退出 2、**不写配置**）：

- 必须是 `glpat-` GitLab PAT 且 `active`；
- 接口报告的 `scopes` 要有 `api` 或 `self_rotate`（GitLab 16.10+）；
- 拿不到 `scopes` 也拒绝——开关的承诺是「到期前一定换得掉」；
- 条目必须是 `_authToken` 字面值，`${VAR}` 不行。

拒绝时输出会点名是哪组、缺什么。**缺 scope 的提示必须原样转告用户**：去 GitLab 头像 →
Preferences → Access tokens → Add new token，勾选 `api`（或 `self_rotate`），用
`set-token` 换进 `.npmrc` 后重新 `auto on`。npmjs token 和 JWT 永远开不了自动换新，直说原因即可。

开关打开后的行为：

- `npm-token refresh` 不带 `--file` / `--if-days` 时按保存的值走，**定时任务里写 `npm-token refresh` 就行**；显式传参优先；
- `refresh` 没给 `--host` / `--project` 时遍历文件里所有组：换不了的组写到 stderr 跳过，其它组照换；有跳过就退出 2；
- TUI 启动时（开关指向当前文件）对已进阈值的一组自动换新，一次只换一组；
- agent 不要替用户擅自 `auto on`：换新会让旧 token 立刻作废，先问清楚再开。

## 5. 安装与升级

```bash
curl -fsSL https://raw.githubusercontent.com/hongmengchen/npm-token/main/install.sh | sh
```

Windows PowerShell：`irm https://raw.githubusercontent.com/hongmengchen/npm-token/main/install.ps1 | iex`

自己升级（非 TTY 输出纯文本，适合脚本）：

```bash
npm-token upgrade --check   # 只检查新版本
npm-token upgrade           # 下载、校验 SHA-256、原子替换自身
```

用 hmck 统一管理时：

```bash
hmck install npm-token
hmck upgrade npm-token
```

## 6. agent 自己的 skill 文件

`npm-token skill` 会把本文件写到 `~/.claude/skills/npm-token/SKILL.md`，内容跟程序版本一致；
升级 npm-token 时 hmck 会带着刷新。`npm-token skill --print` 只打印不写文件。

## 7. 在本仓库里改代码时

- 本仓库的 `skills/npm-token-use/SKILL.md` 是唯一维护源（由 `skill.go` 通过 `go:embed` 打进二进制）；合入 `main` 后会经 `.github/workflows/sync-skills.yml` 自动同步到 `hongmengchen/skills`。
- 版本号在 `main.go` 的 `var version`；打 tag（`git tag vX.Y.Z && git push origin vX.Y.Z`）
  触发 `.github/workflows` 构建六平台二进制并发布。
- 改完检查 `gofmt -l .`、`go vet ./...` 和 `go build -o npm-token .`。`go test ./...` 只在不挂载用户目录、凭据或配置的隔离环境中运行；不要在 Windows 主机直接运行完整测试。
- 测试一律用临时 `.npmrc` 和 `httptest` 假服务，**不要碰真实的 `~/.npmrc`**。
- 不要往仓库里写公司内部信息（真实 registry 域名、项目 id、用户名、token）。
  示例统一用 `git.example.com`、`123`、`alice` 这种假值。

## 8. 常见问题

| 现象 | 原因 / 处理 |
| --- | --- |
| `没有 //host/:_authToken 条目` | `.npmrc` 里没有 token，或用了别的写法（`_auth` 也支持） |
| `valid: null` | 没问出来：网络不通、代理、token 没 self 权限；不代表失效 |
| `文件里有 N 组不同的 token` | 用 `--host` / `--project` 指定一组，或 `--all` |
| `跳过 …（值来自环境变量 …）` | 默认不动 `${VAR}` 条目；要硬改加 `--force` |
| `复验不通过` 后看到 `已还原` | 新 token 无效，原文件已经恢复，换个 token 再来 |
| `npm whoami` 对 GitLab 报 E401 | GitLab 不认这个接口，正常；用 `npm-token check` |
| `rotate` 报 403 / 提示 `self_rotate` | token 缺 `api`、`self_rotate` scope，或实例低于 16.10；去 GitLab 建个带 `api` 的 PAT |
| `rotate` 报 token 已失效或过期 | 死 token 不能自我轮换，只能让用户手工建新的，再 `set-token` |
| 换完别的机器 npm 也 401 了 | 旧 token 已作废，且复用检测可能连带撤销家族；在那台机器上重新 `set-token` 或 `rotate` |
| `refresh` 打出「跳过 …」并退出 2 | 那组换不了（npmjs / JWT / 缺 scope / `${VAR}`），只跳过它，其它组照换；不想看到就 `--host` 指定一组 |
| `auto on` 提示缺 `api` / `self_rotate` | 建 PAT 时 scopes 勾选 `api`（或 GitLab 16.10+ 的 `self_rotate`），`set-token` 写入后重新 `auto on` |
| 自动换新配置在哪，想删掉 | macOS `~/Library/Application Support/npm-token/config.json`，Linux `~/.config/npm-token/config.json`；`npm-token auto off` 等同于关掉，文件里没有 token |
| 定时任务怎么写 | `npm-token refresh`（开关开着就按保存的文件和阈值走），能配 `--json` 便于看结果 |
