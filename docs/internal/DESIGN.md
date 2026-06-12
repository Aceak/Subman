# Subman — Subscription Manager 设计文档

## 1. 项目概述

Subman 是一个订阅配置管理工具，用于下载和管理代理软件的订阅配置文件。项目分为两部分：

- **CLI**：用户交互界面，管理订阅的增删改查、启停控制
- **Daemon**：后台守护进程，按配置周期自动拉取更新订阅

默认目标代理软件：Clash（UA、配置格式等以 Clash 为默认）。

---

## 2. 命令清单

### 2.1 `init` — 初始化

```
subman init [--dir <path>] [--force]
```

- 创建数据目录（默认 `/etc/subman/`），生成 `config.yaml`
- 安装 systemd service 文件到 `/etc/systemd/system/subman.service`
- `--force` 覆盖已有配置
- `--dir <path>` 自定义目录

### 2.2 `config` — 交互式配置订阅（唯一的增/改入口）

```
subman config [<name>]
```

- 不带参数：交互式新增订阅，步骤见下
- 带 name：编辑已有订阅，预填当前值，可修改全字段

交互步骤：
1. 订阅名称（name）—— 唯一标识
2. 远程 URL
3. 自定义 User-Agent（默认：`clash`）
4. 是否启用自动更新（默认：是）
5. 更新周期（默认：24h，支持 `1h` / `6h` / `12h` / `24h` / `cron` 表达式）
6. 配置存放目录（默认：`profiles/<name>/`，相对于 subman 根目录）
7. 下载后文件名（默认：`config.yaml`）
8. 可选：请求头（自定义 Header，如 Token 认证）
9. 可选：代理设置（用于下载订阅的代理）

确认后写入配置 → 通知 daemon reload → **立即触发首次拉取**，验证 URL 可达性和内容格式。

### 2.3 `remove` / `rm` — 删除订阅

```
subman remove <name> [--purge]
```

- 从配置中移除
- `--purge` 同时删除已下载的配置文件

### 2.4 `list` / `ls` — 列出订阅

```
subman list [--verbose|-v]
```

简洁列表：

```
NAME      AUTO    INTERVAL
sub1      ON      24h
sub2      sub.yaml       ON      6h         2026-06-11 12:30     ✗ timeout
sub3      nodes.txt      OFF     -          2026-06-10 08:00     ✓ OK (15KB)
```

`--verbose` 额外显示：URL、输出路径、下次更新时间。

### 2.5 `status` — 查看订阅状态

```
subman status [<name>]
```

显示指定或所有订阅的详细状态：

```
Subscription: sub1
  URL:              https://xxx.com/link
  UA:               clash
  Auto Update:      enabled
  Interval:         24h
  Last Update:      2026-06-11 10:00:32 CST
  Next Update:      2026-06-12 10:00:32 CST
  Last Status:      success (23541 bytes)
  Output:           /etc/subman/profiles/sub1/config.yaml
  Created:          2026-06-01 12:00:00 CST
```

### 2.6 `update` — 手动更新

```
subman update [<name>] [--all] [--force]
```

- 通过 IPC 通知 daemon 立即执行一次更新，**阻塞等待**下载结果并显示
- `--all` 更新全部订阅
- `--force` 强制更新（忽略 ETag，重新下载）
- daemon 未运行时提示用户先 `start`

### 2.7 `start` — 启动 daemon

```
subman start [--foreground|-f]
```

- 以后台 daemon 模式启动
- `--foreground` 前台运行（调试用）
- 写入 PID 文件
- 检查是否已运行

### 2.8 `stop` — 停止 daemon

```
subman stop
```

- 读取 PID 文件，发送 SIGTERM
- 等待进程退出，清理 PID 文件

### 2.9 `restart` — 重启 daemon

```
subman restart
```

相当于 `stop` + `start`。

### 2.10 `log` — 查看日志

```
subman log [--follow|-f] [--lines <n>]
```

- 查看 daemon 运行日志
- `--follow` 持续输出（tail -f）
- `--lines` 显示最近 N 行


```
subman uninstall [--purge]
```

1. 停止 daemon
2. 移除 systemd/launchd service
3. 删除配置目录和数据目录（`--purge`）
4. 默认 `--purge` 为 false，保留配置文件以便重装

### 2.12 `daemon` — daemon 本体入口

```
subman daemon
```

内部命令，由 `start` 或 service manager 调用，不直接暴露给用户。

---

## 3. 架构设计

### 3.1 总体架构

```
┌─────────────────────────────────────────────────┐
│                    subman CLI                     │
│  ┌──────────┐ ┌──────────┐ ┌──────────────────┐  │
│  │  config   │ │  list    │ │  start/stop/...  │  │
│  │  remove   │ │  status  │ │  update          │  │
│  └────┬──────┘ └────┬─────┘ └────────┬─────────┘  │
│       │              │               │             │
│       ▼              ▼               ▼             │
│  ┌────────────────────────────────────────────┐   │
│  │          Config / State / Logger             │   │
│  │   (/etc/subman/config.yaml)                  │   │
│  │   (/etc/subman/state.json)                   │   │
│  │   (/etc/subman/daemon.log)                   │   │
│  └────────────────────────────────────────────┘   │
│                       │                            │
│              Unix Socket (IPC)                     │
│              /etc/subman/daemon.sock               │
│                       │                            │
└───────────────────────┼────────────────────────────┘
                        │
┌───────────────────────┼────────────────────────────┐
│              subman-daemon (后台进程)               │
│                       │                            │
│  ┌────────────────────▼───────────────────────┐   │
│  │              IPC Server                     │   │
│  │  - 接收 CLI 指令                            │   │
│  │  - update / reload / shutdown               │   │
│  └────────────────────┬───────────────────────┘   │
│                       │                            │
│  ┌────────────────────▼───────────────────────┐   │
│  │              Scheduler                      │   │
│  │  - 定时读取配置，计算下次更新                 │   │
│  │  - 到时触发下载                              │   │
│  └────────────────────┬───────────────────────┘   │
│                       │                            │
│  ┌────────────────────▼───────────────────────┐   │
│  │              Downloader                     │   │
│  │  - HTTP GET 订阅 URL                        │   │
│  │  - 自定义 UA / Headers / Proxy              │   │
│  │  - 原子写入本地文件                          │   │
│  │  - 写回状态到 config.yaml                    │   │
│  └────────────────────────────────────────────┘   │
└───────────────────────────────────────────────────┘
```

### 3.2 目录结构（单目录模式）

所有数据统一存放在一个目录下，默认 `/etc/subman/`（root 安装），可通过 `--dir` 自定义。

```
/etc/subman/                        (或 custom --dir)
├── config.yaml                     # 主配置文件（订阅 + 运行时状态）
├── state.json                      # daemon 运行时元信息（pid, started_at, version）
├── daemon.log                      # daemon 日志
├── daemon.sock                     # CLI ↔ Daemon Unix Socket
└── profiles/                       # 下载的订阅配置输出
    ├── sub1/
    │   └── config.yaml
    └── sub2/
        └── config.yaml
```

| 文件 | 说明 |
|------|------|
| `config.yaml` | 所有订阅配置 + 全局默认值 |
| `state.json` | daemon 元信息（pid, started_at, version） |
| `daemon.log` | daemon 更新日志 |
| `daemon.sock` | CLI ↔ daemon IPC socket |
| `profiles/<name>/` | 每个订阅的配置文件输出目录 |

> `SUBMAN_HOME` 环境变量可覆盖根目录路径。

### 3.3 Systemd Service（system-level）

以 root 运行，service 文件安装到 `/etc/systemd/system/subman.service`：

```ini
[Unit]
Description=Subman subscription updater daemon
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/subman daemon
Restart=on-failure
RestartSec=30
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

**为什么 system-level 而非 user-level：**

| 维度 | system-level | user-level |
|------|-------------|------------|
| 启动时机 | 系统启动即运行 | 用户登录后才启动 |
| 生命周期 | 不受用户登出影响 | 登出即终止 |
| 权限 | root，可写 `/etc` 等路径 | 受用户权限限制 |
| 适用场景 | **服务器/软路由长期运行** ✓ | 桌面用户 |

> 使用场景是软路由/服务器上长期运行，system-level 更合适。

### 3.4 数据模型

#### 订阅配置 (config.yaml)

```yaml
# /etc/subman/config.yaml
version: 1

# 全局默认值
defaults:
  user_agent: "clash"
  auto_update: true
  interval: "24h"
  output_dir: ""  # 空表示默认（profiles/<name>/）

# 订阅列表
subscriptions:
  - name: "my-sub"
    url: "https://example.com/subscribe?token=xxx"
    user_agent: ""               # 留空则用 defaults
    auto_update: true            # *bool，不填则用 defaults
    interval: ""                 # 留空则用 defaults
    output_dir: ""               # 留空则用 defaults（profiles/<name>/）
    filename: "config.yaml"      # 输出文件名
    headers:                     # 自定义请求头
      Authorization: "Bearer xxx"
    proxy: ""                    # 下载代理 URL
    # 以下为运行时状态（不手动编辑）
    last_update: "2026-06-11T10:00:32+08:00"
    last_status: "success"
    last_error: ""
    last_size: 23541
    next_update: "2026-06-12T10:00:32+08:00"
    created_at: "2026-06-01T12:00:00+08:00"
    etag: ""                     # HTTP ETag，用于增量更新
```

#### Daemon 元信息 (state.json)

```json
{
  "pid": 12345,
  "started_at": "2026-06-11T10:00:00+08:00",
  "version": "0.1.0"
}
```

CLI 通过读取 `state.json` 获取 daemon PID，用于 `start`/`stop`/`restart` 进程管理。

> 订阅运行时状态（last_update, last_status 等）直接写回 config.yaml，保持简单。

### 3.5 CLI ↔ Daemon 交互

**CLI 是管理面，Daemon 是执行面**。下载、更新全由 daemon 负责，CLI 通过 Unix Socket 发指令。

```
CLI 命令                          交互方式
─────────                        ────────
list / status / info / log       直接读文件（config.yaml / daemon.log）
config / remove                  直接写 config.yaml，然后自动发 IPC reload 给 daemon
update                           发 IPC 给 daemon，阻塞等待下载完成并显示结果
start / stop / restart           通过 PID 文件 + 信号管理 daemon 进程
```

#### IPC 协议

Unix Domain Socket，JSON 请求-响应，一请求一响应，同步阻塞：

```
Request:   {"id":"uuid","method":"update","params":{"name":"my-sub"}}
Response:  {"id":"uuid","result":{"status":"ok","size":23541}}
Error:     {"id":"uuid","error":{"code":-1,"message":"not found"}}
```

#### 方法列表

| method | params | 说明 |
|--------|--------|------|
| `ping` | — | 存活检测 |
| `reload` | — | 重读 config.yaml，重建调度 |
| `update` | `{name}` | 立即更新指定订阅 |
| `update_all` | — | 立即更新全部订阅 |
| `shutdown` | — | 优雅退出 |

> `list` / `status` / `info` 不走 IPC——CLI 直接读 config.yaml。这些是纯读操作，daemon 已经把运行时状态写回配置文件了，没必要绕一圈。

### 3.6 Daemon 调度逻辑

```
1. 启动时加载 config.yaml
2. 检查各订阅输出文件是否存在：
   a. 文件缺失 → 立即下载（并行、上限 5）
   b. 下载失败 → 跳过，不崩溃
3. 对每个 auto_update=true 的订阅：
   a. 计算 next_update（基于 interval 和 last_update）
   b. 如果 next_update 已过或 last_update 为空 → 立即执行一次更新
4. 主循环：
   a. 计算最近的 next_update 时间
   b. sleep 到该时间（收到 IPC update/reload 指令时提前唤醒）
   c. 对到期的订阅执行更新，并行下载、上限 5
   d. 更新 last_update, last_status, next_update
5. 收到 SIGTERM / IPC shutdown → 优雅退出
```

更新流程：

1. HTTP GET 请求订阅 URL（带自定义 UA、Headers、ETag、代理，超时 30s）
2. 304 → 标记成功（内容未变）；非 2xx → 失败；响应体空 → 失败
3. 原子写入：临时文件 + rename

4. 记录结果到日志和状态，日志按天滚动

#### 下载策略

| 项 | 设定 |
|----|------|
| 超时 | 30 秒 |
| 重试 | 不重试（失败直接标记，1h 后重试） |
| 并发 | 多个订阅同时到期时并行下载，上限 **5** |
| 校验 | HTTP 非 2xx → 失败；304 → 内容未变，标记成功；响应体为空 → 失败 |
| ETag | 保存响应 ETag，后续请求带 `If-None-Match`，支持 304 |
| Force | `--force` 跳过 ETag，强制重新下载 |
| Proxy | 支持 HTTP 代理，按订阅配置 |

---

## 4. 你认为可能遗漏的点

对比你的原始描述，我补充了以下内容：

### 4.1 CLI 层面
| 命令 | 说明 |
|------|------|
| `remove` | 删除订阅，`--purge` 清理文件，删除后自动通知 daemon reload |
| `update` | 手动触发更新，IPC 阻塞等待结果 |
| `log` | 查看 daemon 日志 |
| `info` | 查看单个订阅完整配置 |
| `restart` | start+stop 糖命令 |
| `config` | 唯一交互式增/改入口，保存后自动通知 daemon reload |

### 4.2 功能层面
| 功能 | 说明 |
|------|------|
| 自定义请求头 | 很多订阅需要 Token 认证 Header |
| 代理设置 | daemon 下载订阅时可能需要走代理 |
| Hook 脚本 | 下载前/后执行自定义脚本（如 reload Clash） |
| 原子写入 | 避免写入中途被读取导致损坏 |
| ETag 支持 | 避免重复下载未变化的配置 |
| 更新重试 | 失败后自动重试 N 次 |
| 并发订阅 | 用户可能有多个订阅源 |
| 全局默认值 | 减少每个订阅的重复配置 |

### 4.3 不做（或后续再议）

1. **格式检测/转换** — 先不做，原样下载保存
2. **合并策略** — 各存各的，不合并
3. **备份机制** — 先不做，原子写入已足够
4. **通知** — 先不做
5. **多代理支持** — UA 可自定义，输出格式先不管
6. **配置模板** — 先不做
7. **导入/导出** — 后续再议

---

## 5. 已确认决策

| # | 决策 | 说明 |
|----|------|------|
| 1 | **语言** | Go，单二进制，cobra + goroutine |
| 2 | **配置格式** | YAML |
| 3 | **下载内容** | 原样保存，不解析/转换/合并 |
| 4 | **多代理** | 架构预留，UA 可自定义 |
| 5 | **目录布局** | 单目录 `/etc/subman/`，可通过 `--dir` 自定义 |
| 6 | **Service** | system-level systemd，`init` 时自动安装 |
| 7 | **添加后首次拉取** | `add`/`config` 后立即下载，验证 URL 和内容 |
| 8 | **update 行为** | IPC 阻塞等待，daemon 未运行时提示先 `start` |
| 9 | **reload** | `add`/`remove`/`edit` 后自动通知 daemon reload |
| 10 | **超时** | HTTP 请求 30 秒超时 |
| 11 | **重试** | 不重试，失败等下个周期 |
| 12 | **并发** | 并行下载，上限 5 |
| 13 | **内容校验** | HTTP 非 2xx / 304 → 失败/不变；响应体为空 → 失败 |
| 14 | **HTTP 代理** | 支持 http:// 代理，按订阅配置 |

| 16 | **日志滚动** | 按天滚动，旧文件重命名为 `daemon-YYYY-MM-DD.log` |

---

## 6. 项目代码结构（草案）

```
subman/
├── cmd/
│   └── subman/              # 唯一入口，daemon 模式通过 subcmd 切换
│       └── main.go
├── internal/
│   ├── cli/                 # CLI 命令 (cobra)
│   │   ├── root.go          # 根命令 + notifyDaemon + 公共函数
│   │   ├── init.go          # 初始化目录 + systemd service
│   │   ├── config.go        # 交互式新增/编辑订阅（唯一增改入口）
│   │   ├── remove.go        # 删除订阅（自动 reload daemon）
│   │   ├── list.go          # 列出订阅
│   │   ├── status.go        # 查看订阅运行状态
│   │   ├── info.go          # 查看订阅完整配置
│   │   ├── update.go        # IPC 触发 daemon 立即更新
│   │   ├── start.go         # 启动 daemon
│   │   ├── stop.go          # 停止 daemon
│   │   ├── restart.go       # 重启 daemon
│   │   ├── log.go           # 查看日志
│   │   ├── uninstall.go     # 卸载
│   │   ├── ipc.go           # IPC 客户端
│   │   └── daemon_cmd.go    # daemon 子命令入口
│   ├── daemon/              # Daemon 核心
│   │   ├── daemon.go        # 入口、进程管理
│   │   ├── scheduler.go     # 定时调度
│   │   ├── downloader.go    # HTTP 下载
│   │   └── ipc.go           # Unix Socket IPC
│   ├── config/              # 配置读写
│   │   └── config.go
│   ├── state/               # 运行时状态管理
│   │   └── state.go
│   └── logger/              # 日志
│       └── logger.go
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

---

---

请 review 这份设计，特别是第 4、5 节，确认方向后我们开始写代码。
