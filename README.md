# TC Privacy

[![Build](https://github.com/lins/tc-privacy/actions/workflows/build.yml/badge.svg)](https://github.com/lins/tc-privacy/actions/workflows/build.yml)

用 [MyGo](https://github.com/egoist/mygo) 原生 UI 写的 think-cell 隐私小工具：**重制设备指纹 → 关闭遥测 → hosts 域名屏蔽**，支持 Windows 与 macOS，纯 Go、无 WebView，单个可执行文件约 12 MB。

![开启状态](docs/preview-on.png)

## 下载

GitHub Releases（v1.0.0）：https://github.com/lins/tc-privacy/releases/tag/v1.0.0

| 平台 | 文件 |
|---|---|
| Windows x64 安装包 | [TC-Privacy-1.0.0-Windows-x64-Setup.exe](https://github.com/lins/tc-privacy/releases/download/v1.0.0/TC-Privacy-1.0.0-Windows-x64-Setup.exe) |
| Windows x64 便携版 | [TC-Privacy-1.0.0-Windows-x64-Portable.zip](https://github.com/lins/tc-privacy/releases/download/v1.0.0/TC-Privacy-1.0.0-Windows-x64-Portable.zip) |
| macOS Universal（ad-hoc 签名） | [TC-Privacy-1.0.0-macOS-universal-adhoc.dmg](https://github.com/lins/tc-privacy/releases/download/v1.0.0/TC-Privacy-1.0.0-macOS-universal-adhoc.dmg) / [zip](https://github.com/lins/tc-privacy/releases/download/v1.0.0/TC-Privacy-1.0.0-macOS-universal-adhoc.zip) |
| 校验和 | [SHA256SUMS.txt](https://github.com/lins/tc-privacy/releases/download/v1.0.0/SHA256SUMS.txt) |

## 功能

| 项目 | 说明 |
|---|---|
| 一键防护 | 默认顺序：**① 重置设备指纹 → ② 关闭遥测 → ③ 屏蔽域名**。首次启动自动执行一次，之后由用户开关控制。 |
| 关闭遥测 | Windows 写 HKCU/HKLM `SOFTWARE\Policies\think-cell` 的 `updates\enabled=0`、`reports\enabled=0`、`nofirststart=1`；macOS 写 `com.microsoft.office` 域下的 3 个 think-cell 偏好键。 |
| 域名屏蔽 | 在系统 hosts 写入带标记的托管段（`0.0.0.0`），只改自己的段落，不碰其它 hosts 记录；支持一键解除。 |
| 设备指纹 | 重新生成 `settings.xml` 中的 `m_strGuid`（26 位大写 base32，遥测 `systemid`），清空使用统计/遥测计数/时间戳/哈希，同步 `settings.xml.bak`，并清洗日志里的旧 GUID。 |
| 独立开关 | 总开关、关闭遥测、域名屏蔽、立即重置指纹均可单独操作；开启/关闭后自动重新读取真实状态。 |
| 首次运行 | 默认自动执行完整三步流程，完成后记住初始化状态，后续启动不会反复重制指纹。 |

### 开关语义

| 操作 | 行为 |
|---|---|
| 总开关 开 | 先重置设备指纹，再关闭遥测，再屏蔽域名（每次打开总开关都会换一个新指纹）。 |
| 总开关 关 | 恢复遥测策略 + 解除域名屏蔽；**不回滚已经重置的新指纹**（避免恢复旧设备身份）。 |
| 关闭遥测 开/关 | 只应用/恢复遥测策略，不重置指纹。 |
| 域名屏蔽 开/关 | 只写入/移除 hosts 托管段。 |
| 重置 | 只重制设备指纹，不动遥测策略与 hosts。 |

恢复遥测时优先还原本工具第一次关闭前保存的原值；若没有备份，则只删除与本工具写入值相同的策略项。若关闭前系统里本来就存在关闭策略，恢复后会如实显示“仍为关闭状态”。

## 屏蔽的域名（11 个）

```text
update.appcom.think-cell.com
server.think-cell.com
bug.appcom.think-cell.com
authentication.appcom.think-cell.com
usage.appcom.thinkcell.com
app.prod.ai.think-cell.com
freepik.appcom.think-cell.com
pexels.appcom.think-cell.com
unsplash.appcom.think-cell.com
www.think-cell.com
static.think-cell.com
```

来源：`thinkcell-tools/docs/analysis.md` 中确认的 think-cell 15.x 更新、遥测、错误报告、素材库认证、Assist 与官网静态资源域名。

> `https://update.appcom.think-cell.com/?licensekey=XXXXX-XXXXX-XXXXX-XXXXX-XXXXX` 这种带 `licensekey` 查询参数的更新上报 URL 同样会被拦截：hosts 按主机名匹配，`0.0.0.0 update.appcom.think-cell.com` 覆盖该主机下所有路径和查询参数。该域名自 v1.0.0 起就在屏蔽列表中。

## 界面

- 420 × 580 紧凑窗口，原生 GPU 绘制（Windows Direct3D 11 / macOS Metal），自动跟随系统深浅色。
- 顶部状态胶囊（未开启 / 部分开启 / 防护中 / 处理中）、一键防护卡、两项独立开关、指纹卡片、状态行、最近操作日志、权限与版本信息。
- 开启状态、未开启状态、关闭后状态见 `docs/preview-*.png`。

| 开启 | 未开启 |
|---|---|
| ![开启](docs/preview-on.png) | ![未开启](docs/preview-off.png) |

## 运行与提权

- **Windows**：启动时若不是管理员，会通过 UAC 自动以管理员身份重新启动，保证 hosts 与 HKLM 策略一次写入成功；取消 UAC 时仍以标准用户界面运行，仅写 HKCU，并在右下角显示“提升权限”按钮。域名屏蔽在标准用户下会明确提示需要管理员权限。
- **macOS**：遥测偏好直接写入当前用户域；修改 `/etc/hosts` 与刷新 DNS 缓存时由系统弹出管理员授权框（`osascript ... with administrator privileges`）。取消授权会在界面提示。
- 指纹文件位于用户目录，不需要管理员权限。
- 指纹重置时若检测到 PowerPoint / Excel 正在运行，会给出“重启 Office 生效”的提醒（不阻断操作）。
- 域名写入后自动刷新 DNS 缓存（Windows `ipconfig /flushdns`；macOS `dscacheutil -flushcache` + `mDNSResponder`）。

## 备份与状态文件

| 路径 | 内容 |
|---|---|
| `~/.tc_privacy/state.json` | 是否已完成首次运行、上次指纹重置记录 |
| `~/.tc_privacy/hosts.backup` | 第一次写入 hosts 前的原始内容 |
| `~/.tc_privacy/telemetry_win_backup.json` | Windows：关闭遥测前 HKCU/HKLM 策略原值 |
| `~/.tc_privacy/telemetry_mac_backup.plist` + `telemetry_mac_meta.json` | macOS：`com.microsoft.office` 原偏好导出 |
| `settings.xml.tc-fp-<时间戳>.bak` | 每次指纹重置前，在 `settings.xml` 同目录生成的备份 |
| `settings.xml.bak.tc-fp-<时间戳>.bak` | 同步 `settings.xml.bak` 前的备份 |
| `~/.tc_fingerprint_backup.json` | 与旧 Python 工具兼容的最近一次指纹重置记录（新工具也会读取它来显示上次重置时间） |

## 构建

环境：Go 1.27.5（`go.mod` 已声明；Go 1.27.3+ 可由工具链自动切换）、MyGo `v1.0.0-beta.13`。原生 UI 不需要 Bun 或 WebView。

```sh
cd tc-privacy

# 开发（热重载）
go tool mygo dev

# 本机平台打包
go tool mygo build

# 同时构建 Windows x64 与 macOS Universal
go tool mygo build -platform windows/amd64,darwin/universal
```

已构建产物：

| 平台 | 产物 |
|---|---|
| Windows x64 | `build/windows-amd64/TC Privacy.exe`、`build/windows-amd64/tc-privacy-setup-1.0.0-amd64.exe`（NSIS 安装包） |
| macOS Universal | `build/darwin-universal/TC Privacy.app`（arm64 + amd64 fat binary） |

> macOS 产物是在 Windows 上交叉编译的 `.app`：未签名、未公证，也没有生成 `.dmg`（签名/公证/制作 dmg 需要 macOS）。在 Mac 上首次打开前可执行：
>
> ```sh
> xattr -dr com.apple.quarantine "TC Privacy.app"
> codesign --force --deep --sign - "TC Privacy.app"
> ```
>
> 正式分发请在 macOS 上用 Developer ID 执行 `go tool mygo build -platform darwin/universal`，由 MyGo 完成签名、公证与 dmg 打包。
>
> Windows 安装包与可执行文件未做代码签名，SmartScreen 可能提示未知发布者。签名可在本地或 CI 中配置 `windows.certificate`（PFX + `MYGO_WINDOWS_CERTIFICATE_PASSWORD`）或 `windows.signCommand`（硬件令牌 / 云签名，`%1` 为待签文件），详见 MyGo 文档 `docs/distribution.md` 的“代码签名”一节。

## GitHub Actions 在线构建

工作流：[`.github/workflows/build.yml`](.github/workflows/build.yml)

- **push / PR / 手动运行（workflow_dispatch）**：在 `windows-latest` 与 `macos-15-intel` 上分别测试并构建，运行结束后在 Actions 运行页面的 **Artifacts** 下载：
  - `windows-x64`：`TC-Privacy-1.0.0-Windows-x64-Setup.exe`、`TC-Privacy-1.0.0-Windows-x64-Portable.zip`
  - `macos-universal`：`TC-Privacy-1.0.0-macOS-universal-adhoc.dmg`、`TC-Privacy-1.0.0-macOS-universal-adhoc.zip`
- **推送 `v*` 标签**：额外运行 `Publish GitHub Release`，把上述产物和 `SHA256SUMS.txt` 发布到 Releases，免登录直接下载：

  ```sh
  git tag v1.0.0
  git push origin v1.0.0
  ```

- **可选 Windows 代码签名**：在仓库 `Settings → Secrets and variables → Actions` 添加：
  - `WINDOWS_CERTIFICATE_BASE64`：`.pfx` 文件的 Base64（`[Convert]::ToBase64String([IO.File]::ReadAllBytes("cert.pfx"))`）
  - `WINDOWS_CERTIFICATE_PASSWORD`：PFX 密码

  未配置这两个 secret 时构建为未签名版本；配置后工作流会写入临时 PFX、修改 `mygo.json` 的 `windows.certificate`，由 MyGo 自动签名应用、安装包和卸载器。
- macOS CI 产物为 ad-hoc 签名，未公证；公开分发仍需 Developer ID 签名与公证。

## 测试与验证

```sh
# 全部单元测试（核心逻辑 + MyGo Tester 界面交互）
go test ./...

# MyGo 原生 UI 静态检查（信号读取、元素创建位置等）
go tool mygo vet .

# 无窗口渲染预览图到 docs/
# PowerShell: $env:TC_PRIVACY_PREVIEW_DIR = "docs"; go test -run TestRenderPreview .

# 演示模式：使用临时沙箱与内存策略，不读写真实注册表/hosts
./build/windows-amd64/"TC Privacy.exe" --demo --no-elevate
```

测试覆盖：

- 指纹重置：GUID 格式/唯一性、遥测字段清空、计数置零、`settings.xml.bak` 同步、日志清洗、备份文件、畸形 XML 跳过。
- hosts：CRLF/LF 保持、无关条目保留、幂等、部分屏蔽识别、备份、解除。
- 遥测策略：Windows 注册表读写/备份/恢复/无备份回退/HKLM 冲突/HKCU-only 降级/真实注册表测试键往返；macOS plist 解析与 3 项策略判定。
- 编排顺序：首次开启严格按“指纹 → 遥测 → hosts”执行；总开关关闭与再次开启；独立开关不误触发指纹重置。
- 界面：MyGo `ui.Tester` 模拟点击三个开关与重置按钮，断言状态、日志顺序、布局边界，并检查 `Untracked` / `OwnedWrites` / `StaticEffects` 为空。
- 构建产物：Windows 演示模式启动 + `mygo-automation` 实际点击总开关、读取界面树并截图验证。

## 项目结构

```text
tc-privacy/
├── main.go                 应用入口、Windows 自动提权、窗口创建
├── app.go                  状态信号、首次运行/开关/重置操作调度
├── view.go                 紧凑原生 UI 布局与主题
├── icons.go                内嵌 SVG 图标
├── automation_e2e.go       e2e 构建标签下的自动化插件（发布构建不包含）
├── main_test.go            MyGo Tester 界面与交互测试
├── internal/privacy/
│   ├── service.go          状态快照与“指纹→遥测→域名”编排
│   ├── fingerprint.go      settings.xml 指纹重置
│   ├── hosts.go            hosts 托管段、备份、状态
│   ├── hosts_windows.go    Windows hosts 写入 + DNS 刷新
│   ├── hosts_darwin.go     macOS osascript 提权写入 + DNS 刷新
│   ├── telemetry_windows.go / telemetry_darwin.go / telemetry_other.go
│   ├── privilege_windows.go Windows UAC 提权重启
│   ├── prefs.go            macOS plist 解析
│   ├── state.go / env.go / result.go / demo.go
│   └── *_test.go
├── resources/icon.svg|png  应用图标
├── docs/preview-*.png      无窗口渲染预览图
└── mygo.json               MyGo 应用配置
```
