<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/horizontal-dark.png">
    <img src="docs/brand/horizontal.png" width="284" alt="npm Token">
  </picture>
</h1>

<p align="center">检查和更新 .npmrc 中的 registry 凭据。</p>

[标识与下载](docs/brand/README.md) · [更新记录](CHANGELOG.md) · [Harness Terminal](https://github.com/hongmengchen/harness-terminal) · [Harness Desk](https://github.com/hongmengchen/harness-desk)

[![CI](https://github.com/hongmengchen/npm-token/actions/workflows/ci.yml/badge.svg)](https://github.com/hongmengchen/npm-token/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/hongmengchen/npm-token)](https://github.com/hongmengchen/npm-token/releases)
[![License](https://img.shields.io/github/license/hongmengchen/npm-token)](LICENSE)

![npm Token 开发认证与配置条目](docs/screenshot.png)

*当前 TUI 界面使用隔离的示例配置；截图不含真实凭据。*

## 开发认证

按 ↑↓ 选择条目。私有凭据按 Enter 或 m 替换，R 轮换，e 查看配置。glab、npm 官方账号按 Enter 或 L 确认后交给官方 CLI 登录，退出后自动检查。npm 官方会话失效不影响独立的 CI OIDC 发布。工具不复制 glab 凭据，不切换整份配置。

```sh
npm-token doctor --project . --json
npm-token login npmjs
npm-token login glab --host git.example.com
```

终端宽度达到 84 列后，左侧选择凭据或官方账号，右侧跟随显示所关联的配置行、项目和访问状态。窄窗口上下排列。按 ← / → 滚动详情，按 e 查看全部配置。按 r 刷新时保留当前视图，私有凭据与官方账号分别更新。

glab 按主机展示状态，优先展示与私有源相关的主机。Windows 还会检查用户安装目录。选中未登录的主机后按 Enter，确认后由 glab 完成登录。尚无主机记录时可手动输入主机名。找不到 glab 时按屏幕提示安装，再按 r 检查。

TUI 按 D 检查启动目录。Agent 首选 doctor。退出码 0 表示检查范围内未发现阻碍，1 表示已发现认证、路由或访问问题，2 表示结果不确定或用法有误。JSON 的 development 为 ready、blocked 或 unknown，privateRegistry 汇总条目和最近到期天数。glab 与 npmjs 独立展示，缺少 CLI 时仍可诊断。输出不含令牌或账号名，路由和问题可能含主机及包名。

诊断合并用户和指定目录的 .npmrc，考虑默认 registry 环境变量。仅验证 package.json 中直接声明的普通依赖、开发依赖和可选依赖，最多 12 个私有包。只对用户已登记的 HTTPS 源按路径选择凭据，不跟随重定向，不使用项目凭据，不执行安装或脚本。遇到项目认证覆盖或未登记私有源会提示待核实。不会遍历工作区、解析锁文件或验证具体版本的 tarball。没有 package.json 时仅检查配置。check 仍检查所有令牌，保持原有用途。

## Harness Desk 2 原生入口

`v2/plugin.json` 声明 Windows x64 的 CLI 和 TUI，均使用包根目录的 `npm-token.exe`。后台直接调用 `npm-token --hd-check-v2`，无需交互。成功输出时退出码为 0，标准输出只有一个 JSON 对象，例如 `{"protocol":2,"status":"ok","message":"凭据检查通过"}`。状态以 `status` 为准，`message` 为固定文案。旧版 `plugin.json`、`--plugin-manifest` 和独立构建保留。

只检查用户级 `~/.npmrc` 的私有 GitLab PAT。不执行 npm 或 glab，不读取项目配置，不触发登录、轮换或写入。明确过期、撤销、停用或身份接口返回 401 时报告 `invalid`。确认有效且剩余时间不超过 14 天时报告 `expiring`。没有适用条目、网络错误、权限受限、身份响应缺字段或项目不可达时返回 `unknown`。多组结果优先级依次为 `invalid`、`expiring`、`unknown`、`ok`。

CLI、TUI 和自动轮换会在请求换新前及写回前重新核对文件、主机、路径、认证键、取值方式及原值。可以移动行或增加注释，条目被删除、替换或重复时整组停止。写回前还会比对文件快照。若远端已换新，旧值已失效，请使用错误提示中的 `.npm-token-recovery-*` 文件核对并手动恢复新值，切勿把恢复文件提交或分享。异常退出后先确认没有轮换任务在运行，核对恢复文件后再清理用户配置文件旁的空 `.rotate.lock` 后缀目录。

## Harness Desk 插件

支持后台激活的 HD 启动时会自动连接已启用的 npm Token，启用砚青即可接收提醒，无需打开终端。使用 HD 1.6.0 至 1.6.2 时，每次启动后仍需打开一次插件。插件启动后检查用户配置中的 GitLab PAT，每 6 小时及配置变化后复查，剩余 14、7、1 天分级提醒。切换工具或进入托盘后继续检查，停用插件或退出 HD 即停止。提醒仅传递固定状态，不包含主机、令牌或项目名。自动换新失败时，独立工具在配置目录记录一个空标记，有效 24 小时，成功换新后清除。点击提醒可回到插件页。默认隐藏详情时只能看到提醒类别。

[Harness Desk](https://github.com/hongmengchen/harness-desk) v1.2.1 及以上的 Windows x64 版支持这个可选插件。准备好 Node.js 24，在「插件 → 发现」中找到 **npm Token** 并安装。点击侧栏的「npm」，再点击右上角的「在终端打开」。在工具主界面按 Esc 退出。

```powershell
hd discover
hd install npm-token --yes
hd run npm-token --tui
hd run npm-token --json -- --version
hd run npm-token --project "C:\\work\\app" --json -- doctor
```

HD 插件包与独立版复用同一份 Windows 可执行文件。使用当前用户的 ~/.npmrc。不会切换项目的 registry。打开终端会检查配置中的 registry 凭据。在终端中确认的修改会影响共用配置。HD 入口不执行自动换新，由插件中心管理版本。卸载插件保留用户配置。请勿在参数中传递凭据。

## Harness Terminal 插件

可以独立使用，也可以从 [Harness Terminal](https://github.com/hongmengchen/harness-terminal) 的终端列表打开。两种入口使用同一个可执行文件和现有配置。退出插件后返回管理器。

```sh
hmck install npm-token
hmck run npm-token
hmck plugin lock npm-token
hmck plugin unlock npm-token
hmck upgrade npm-token
```

[插件清单](plugin.json) 随二进制一同发布。运行 `npm-token --plugin-manifest` 可离线查看，不读取用户配置。使用 `hmck plugin disable npm-token` 停用管理器入口，`hmck plugin enable npm-token` 恢复。停用和锁定只约束管理器，独立命令仍可使用。

## 安装

macOS / Linux：

```bash
curl -fsSL https://raw.githubusercontent.com/hongmengchen/npm-token/main/install.sh | sh
```

Windows（PowerShell）：

```powershell
irm https://raw.githubusercontent.com/hongmengchen/npm-token/main/install.ps1 | iex
```

安装脚本需要 Node.js 和 npm，实际通过 npm 安装命令。

其它方式：

```bash
go install github.com/hongmengchen/npm-token@latest
```

也可以直接运行 `npm install -g @hongmengchen/npm-token`。

支持 macOS、Linux、Windows 的 amd64 / arm64。npm 负责校验包完整性并管理命令入口；独立二进制运行时不需要 Node。

指定版本或目录：

```bash
curl -fsSL .../install.sh | sh -s -- -v v0.4.0 -b ~/bin
```

Windows 上 TUI 建议用 Windows Terminal；老式控制台对 Bubble Tea 的全屏渲染支持较差。

## 为什么需要它

`.npmrc` 里的 token 是纯文本，坏了只会表现为 `npm install` 报 E401：

```
//git.example.com/api/v4/projects/192/packages/npm/:_authToken=glpat-xxxx
```

而 npm 自带的命令查不了这类 token：

| 命令 | 结果 |
| --- | --- |
| `npm whoami --registry=<GitLab>` | E401 / 302 到 npmjs，GitLab 不实现 `/-/whoami` |
| `npm token list` | 只对 npmjs 有效，GitLab 返回 E401 |
| `glab` | 有自己的登录态，不读 `.npmrc` 里的 token |

所以这里直接问各家自己的 API：GitLab PAT 用 `GET /api/v4/personal_access_tokens/self`，
JWT 本地解 `exp`。基础凭据检查使用 `/-/whoami` 或 GitLab API；官方账号状态及登录需要 npm 或 glab。

## 用法

终端里直接运行 `npm-token` 会打开 TUI（管道 / CI 里则输出上面的纯文本；界面样式来自共享的 [tui](https://github.com/hongmengchen/tui) 主题库）：

当前界面见上方截图。

在 TUI 里：`↑↓` 选一组 token → `enter` → 粘贴新值（`ctrl+y` 读剪贴板）→ 确认 → 自动备份、写入、联网复验；新值被拒会当场还原，列表跟着刷新。
按 `R` 走另一条路：让 GitLab 自己换一个新 token，先出确认页，回车才动手。
按 `a` 开关自动换新：开启前跳过 npm 官方账号，逐组确认私有 token 真能自我轮换，有一组不行就说明原因、不开；开启后每次启动 TUI，若有 token 已进阈值就直接换（只换一组，不弹确认页）。标题行显示「自动换新开（≤30 天）」或「自动换新关」。
按 `e` 看 `.npmrc` 的全部 `key=value` 条目（带行号、可翻页，敏感值已打码）。

标题栏显示当前版本并从 npm 检查更新。独立二进制可按 `U` 更新；npm 安装的命令请使用 `npm update -g @hongmengchen/npm-token`。

非交互场景：

```bash
npm-token check                    # 只读检查
npm-token check --json             # 给脚本/agent 用
npm-token check --file ./.npmrc    # 查别的文件
npm-token tui --file ./.npmrc      # 指定文件进 TUI
npm-token upgrade --check          # 只检查新版本
npm-token upgrade                  # 升级自身

# 让 GitLab 自己换一个新 token（旧 token 换完立刻失效）
npm-token rotate --dry-run         # 先看计划
npm-token rotate                   # 换，并沿用原 token 的有效期
npm-token rotate --expires-at 2027-03-31
npm-token refresh                  # 只剩 30 天以内才换，否则什么都不做

# 自动换新开关（存本机配置，不含 token）
npm-token auto status              # 看开关、阈值、管的是哪个文件
npm-token auto on                  # 开启前先确认每组 token 都能自我轮换
npm-token auto on --if-days 15     # 顺便把阈值改成 15 天
npm-token auto off                 # 关掉（阈值和文件路径保留）

# 换 token：从 stdin 读新值（推荐，避免留在 shell 历史里）
echo '<新 token>' | npm-token set-token --host git.example.com

# 只改某个项目、或多组 token 时明确指定
npm-token set-token --project 192 --token <新 token>
npm-token set-token --all --token <新 token>

# 给 agent 装用法说明（升级时 hmck 会一起刷新）
npm-token skill
```

`set-token` 的行为：

1. 只替换选中行的 `=` 之后的内容，其余字节不动
2. 先备份成 `<文件>.bak.<时间>`，再同目录临时文件 + rename 原子写入，权限保持 0600
3. 写完**联网复验**：被明确拒绝（401/403）就**自动还原**，并给出原因；只是网络不通则保留写入并提示备份位置
4. 值是 `${VAR}` 的条目默认跳过（改环境变量更合适），要硬改加 `--force`

退出码：`0` 全部有效 / 换新成功 / 不需要换 · `1` 有 token 失效或过期，或换完的新 token 被 GitLab 拒绝 · `2` 用法错误 / 网络不通 / 没有条目 / 换新失败（旧 token 未被撤销）/ `auto on` 时有 token 不能自动换新 / `refresh` 有组被跳过。

### 自动换新（rotate / refresh）

GitLab 16.10 起支持 PAT 自我轮换。`npm-token rotate` 用**现有 token 自己**调
`POST /api/v4/personal_access_tokens/self/rotate` 拿一个新的，再把 `.npmrc` 里同一串值的条目一起改掉、联网复验：

```bash
npm-token rotate --dry-run             # 只打印计划：换哪组、新的到期日、影响几条（会联网确认 token 状态，但不改文件）
npm-token rotate                       # 真换
npm-token rotate --days 180            # 指定新 token 从今天起有效 180 天
npm-token refresh                      # 剩 30 天以内才换（--if-days 改阈值）
```

- **不用额外提供特权 token**：需要 `api` 或 `self_rotate` scope，GitLab 用的 PAT 通常已经带 `api`。只有 `read_api` 之类不够时才会 403，输出里会直说。
- **不传到期参数时沿用原 token 的有效期**（按 `created_at` → `expires_at` 推算）；原 token 永不过期就也不设到期日。不显式传 `expires_at` 的话，要求强制到期的实例会把新 token 默认成一周。
- **旧 token 在换完那一刻立刻作废，不能回滚。** 别的机器、CI 变量里如果还留着同一串值，那边会一起断；而且 GitLab 有复用检测——旧 token 再被使用会撤销同一家族的所有 token，包括刚换的新 token。换之前先把这些地方清掉。
- 只有 GitLab PAT 能这样换：npmjs 的 token 要求交互式 2FA，工具没法在后台刷新；JWT 由签发方续期。
- 换新后新值先写进同目录的 `.npm-token-recovery-*`（0600），再改 `.npmrc`；复验通过自动删除，没通过会留在那儿并告诉你路径——旧 token 已经死了，这时要么修网络，要么手动把恢复文件里的值写进去。
- `--json` 输出只有掩码，永远不带新 token；脚本可以用 `--no-verify` 跳过复验（离线时），退出码含义不变。

### 自动换新开关（auto）

`rotate` / `refresh` 是「现在就换」，`auto` 是「以后自动换」：把开关和阈值存进本机配置，TUI 启动和定时任务都照它走。

```bash
npm-token auto status          # 开关、阈值、管的文件（--json 给脚本）
npm-token auto on              # 开启
npm-token auto off             # 关闭（阈值和文件保留，下次 on 不用重填）
```

`auto on` 不是记住一个布尔值就完事，它会**先逐组把文件里的 token 查一遍**，确认真的能自我轮换：

- 必须是 GitLab PAT（`glpat-`）且状态 `active`
- 接口报告的 `scopes` 里要有 `api` 或 `self_rotate`；拿不到 `scopes` 也算不确认，同样拒绝
- 条目得是 `_authToken=` 的字面值，不是 `${VAR}` 之类

有一组不满足就整条拒绝、退出码 2，并列出是哪一组、缺什么。**缺 scope 时直接告诉你建 token 时该勾哪个**：

```
不能开启自动换新：下面这些 token 没法在后台刷新

  ✗  glpat-…read
     缺 api / self_rotate scope：去 GitLab 头像 → Preferences → Access tokens → Add new token，
     勾选 `api`（或 `self_rotate`），再用 npm-token set-token 写入（自我轮换要 GitLab 16.10 以上）

修好后重新跑 npm-token auto on。
```

开关打开后：

- `npm-token refresh` 不带 `--file` / `--if-days` 时，按配置里保存的文件和阈值走，**定时任务里直接写 `npm-token refresh` 就行**（显式传参仍然优先）；
- 不指定 `--host` / `--project` 时，`refresh` 会遍历文件里**所有** token 组：能换的换，换不了的（npmjs、JWT 等）跳到 stderr 说明，不影响其它组；有组被跳过时退出码 2；
- TUI 启动时若开关打开、且当前文件就是配置里那个文件，某组 token 已进阈值就直接换新（一次启动只换一组，剩下的交给下次启动或定时 `refresh`）；
- 开关状态存在本机配置文件里，0600，**只放开关、阈值和文件路径，没有任何 token**：
  - macOS：`~/Library/Application Support/npm-token/config.json`
  - Linux：`~/.config/npm-token/config.json`
  - Windows：`%AppData%\npm-token\config.json`

`auto` 只管 GitLab PAT：npmjs 的 token 换不了（要交互式 2FA），JWT 由签发方续期，开启时会跳过 npm 官方账号，其他不符合条件的私有凭据会提示原因。

### 看 `.npmrc` 里的其它条目

除了 token 行，`.npmrc` 还有 registry 映射、`//host/:username`、`strict-ssl` 之类。这些都会列出来：

- `npm-token check` 末尾的 `其它配置`：带行号，一眼看全；
- `npm-token check --json` 的 `settings` 字段：`line / key / value / kind / scope / secret`；
- TUI 里按 `e`：整份文件的 `key=value`，带行号、可翻页。

看起来像秘密的键（`_authToken`、`_password`、带 `token`/`secret`/`apikey` 的自定义键）解析时就打码；值写成 `${VAR}` 的原样显示——那本身没有秘密。

## 支持的 token 类型

| 类型 | 识别方式 | 怎么判断状态 |
| --- | --- | --- |
| GitLab PAT | `glpat-` 前缀 | `/api/v4/personal_access_tokens/self`：active、revoked、scopes、`expires_at`、`last_used_at`；项目条目另外查 `/api/v4/projects/<id>` |
| JWT（K8s / 自建服务常见） | 三段式、载荷含 `exp` | 本地解出 `exp`，不联网 |
| npmjs token | `npm_` 前缀 | `GET /-/whoami` |
| 其它 | — | 尝试 `/-/whoami`，问不出来就标「判断不了」 |

同一串值被多个条目复用时会合并成一组显示，避免重复请求。

## 安全

- `check` 纯只读，不发写请求
- 输出只露头尾（`glpat-…coco`），JSON 里也没有明文（`"token"` 字段是掩码）；`rotate --json` 同样不含新 token
- `.npmrc` 条目视图里敏感值在解析阶段就打码，渲染层拿不到明文
- 备份文件和换新用的恢复文件都是 0600，写在同目录，方便随时 `cp` 回去
- 自动换新开关的配置文件同样是 0600，里面只有开关、阈值和 `.npmrc` 路径，不含任何 token；`auto on` 校验不通过时不会写这个文件
- npm 安装和自更新都会校验包的 SHA-512

## 更新

```bash
npm-token upgrade          # 更新到最新版本
npm-token upgrade --check  # 只检查，不下载
npm-token upgrade --force  # 版本相同也重新安装
```

独立二进制从 npm 查询最新版，校验包的 SHA-512 后再原子替换。通过 npm 安装的命令请使用 `npm update -g @hongmengchen/npm-token`。
装过 agent skill 的话，会用新二进制把 skill 一起刷新。安装目录需要提权时用
`sudo npm-token upgrade`。

TUI 标题栏显示当前版本；独立二进制可按 `U` 更新，npm 管理的命令会提示使用 `npm update -g`。

## Agent skill

`npm-token skill` 会把编入二进制的 [`SKILL.md`](https://github.com/hongmengchen/skills/tree/main/npm-token) 写到
`~/.claude/skills/npm-token/SKILL.md`，agent 在新会话里就能看到这个工具的用法、退出码和
「不要回显 token / 不要碰真实 .npmrc」这类约束。内容随二进制走，版本永远和程序一致：

```bash
npm-token skill            # 安装或更新
npm-token skill --print    # 只看内容，不写文件
npm-token skill --dir DIR  # 写到别的 skills 根目录
```

`hmck install npm-token` / `hmck upgrade npm-token` 装完会自动跑一次 `skill --quiet`。

## 开发

构建需要 Go 1.24+。Skill 的唯一维护源是 [skills 仓库](https://github.com/hongmengchen/skills/tree/main/npm-token)；本仓库跟踪 `.agents/skills/npm-token/` 中由工具生成的锁定版本，供源码构建和 `go install` 使用，不要手工修改。更新 skill 时应通过 skills 工具同步，并同时提交生成副本与锁文件。

使用 Node.js 22.20.0+ 校验或恢复锁定版本：

```bash
npx --yes skills@1.10.1 install --frozen-lockfile --agent claude-code
```

完整测试仅在不挂载用户目录、凭据或配置的隔离环境中运行，不要在 Windows 主机上直接执行：

```bash
gofmt -l .
go vet ./...
go test ./...
go build -o npm-token .
```

测试用 `httptest` 假 GitLab / registry，不依赖网络。push / PR 会跑 CI，发版前也会先跑测试。

## 参与

- [CHANGELOG](CHANGELOG.md) · [CONTRIBUTING](CONTRIBUTING.md)
- 安全问题请按 [SECURITY](SECURITY.md) 走私密报告，不要公开贴真实 token 或 `.npmrc`

## License

本项目采用 [MIT](LICENSE) 协议，Copyright (c) 2026 chenliang。
