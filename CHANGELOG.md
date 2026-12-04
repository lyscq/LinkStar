# 更新日志

本项目版本号遵循 `x.y.z`。发版时以下四处必须同步修改（见 `AGENTS.md`）：
`api/system_api/version.go`、`build/windows/info.json`、`build/windows/wails.exe.manifest`、
`web/admin/src/layout/Sidebar.tsx`（并重新构建 admin 的 dist）。

## 0.7.3 (2026-12-04)

飞牛 fnOS x86 应用包：`LinkStar-0.7.3-x86.fpk`

### 修复

- **STUN 内网穿透周期性断连**：原先 `STUNAlive` 事件只在打洞建立时上报一次，
  之后每轮 25 秒保活成功仅 `continue`、不再上报。入口重定向、MC SRV、DDNS、Webhook
  全都挂在这个事件上，且各自带 5 分钟失败冷却——一旦某次同步失败，冷却结束后
  没有任何心跳再触发重试，端口已经漂移但域名仍指向旧地址，表现为「洞是通的，
  外网却打不开」。现改为 TCP/UDP 每轮保活成功都补报一次 `STUNAlive`。
- **UPnP 误判死洞**：UPnP 端口映射重建（1 分钟检查）/续约（3 小时）失败原先直接
  `return error` 判死整个洞，路由器偶尔抖动即触发重启。现降级为告警并在下一轮重试。
- **重启退避不重置**：退避器 `Reset()` 定义了却从未调用，洞即使稳定跑几天，
  下次故障仍要从 1 分钟退避起算。现改为洞恢复（`STUNAlive`）时重置退避器，
  下次故障从 1 秒起算。

### 新增

- **运行日志清除设置**：日志页「清除全部」左侧新增「清除设置」菜单，支持
  - 手动清除：仅点击时清理；
  - 自动清除：按保留周期清理，可选 1 周 / 半月 / 月 / 年，每 10 分钟检查一次。
  - 配置落盘于 `config/logClearConfig.json`，默认手动 + 1 周，老配置缺字段自动补默认值。
  - 今天的日志目录永不删除（写入 hook 持有当日文件句柄，强删在 Windows 会因占用失败、
    在 Linux 会让新日志写进孤儿文件）。

### 变更

- 版本号统一升至 0.7.3（后端、Windows 构建信息、前端侧栏），并重建 admin 的 dist。
- manifest 的 `desc` / `changelog` 同步更新。

## 0.7.2 (2026-12-04)

飞牛 fnOS x86 应用包：`LinkStar-0.7.2-x86.fpk`

### 新增

- **反代特权端口一键提权**：配置 80/443 后若因权限没起来，状态栏出现「获取端口权限」
  按钮，走受保护的 `POST /api/proxy/privilege`：
  - Windows 用 PowerShell `Start-Process -Verb RunAs` 弹 UAC 后以管理员权限重启；
  - Linux 优先 `pkexec setcap cap_net_bind_service=+ep`，否则 `sudo -n`，成功后自动重启；
  - macOS/其他平台返回明确的 `sudo <程序路径>` 命令。
  - 权限状态通过实际尝试 bind 1021~1023 探测，避免误判。`GET /api/proxy/config`
    新增 `privilege` 字段，前端每 10 秒轮询刷新状态。
- **运行日志一键清除**：日志页右上角新增红色「清除全部」按钮，二次确认后删除
  所有日期的 `info.log` / `err.log`。清除走 `core.ClearLogs()`：在 hook 的锁内关句柄、
  删目录、重建当日文件（锁内不调用 logrus，避免 `Fire` 抢同一把锁死锁），
  并在新文件里写一条「运行日志已清空」留痕。
- **本地测试完整性**：联网 STUN 实验（`TestReuseportUDPWrite`、`TestAllSTUNServers`）
  改为显式开关——设置 `LINKSTAR_LIVE_STUN=1` 才运行，否则 `t.Skip`。
  `go test ./...` 全量通过，不再依赖外网。

### 变更

- 首次打包为飞牛 fnOS x86 应用包（manifest + app.tgz + 生命周期脚本 + 图标），
  以非 root 的 package 用户运行，工作目录设在 `TRIM_PKGVAR` 以持久化 config/data/logs。
