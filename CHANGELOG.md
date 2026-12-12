# 更新日志

本项目版本号遵循 `x.y.z`。发版时以下四处必须同步修改（见 `AGENTS.md`）：
`api/system_api/version.go`、`build/windows/info.json`、`build/windows/wails.exe.manifest`、
`web/admin/src/layout/Sidebar.tsx`（并重新构建 admin 的 dist）。

## 0.7.5 (2026-12-12)

飞牛 fnOS x86 应用包：`LinkStar-0.7.5-x86.fpk`

### 修复

- **UPnP 网关失联导致隧道反复重启（重启次数暴涨到数百次）**：
  - goupnp client 固化了 SSDP 发现时的控制 URL（形如 `http://192.168.50.1:15156/ctl/IPConn`）。
    路由器重启或 UPnP 服务重开后端口变化，旧 client 一直 `connection refused`；
    原代码只在「出口网卡变化」时重新发现，网关自身抖动无法自愈。
  - `AddPortMapping` / `DeletePortMapping` / `CheckPortMapping` 统一接入 `withGatewayRetry`：
    遇到连接拒绝、超时、主机不可达等网络症状时自动重新发现网关并重试一次。
    发现过程串行化并带 30 秒冷却，防止多个隧道同时触发 SSDP 发现风暴；
    只有发现到可用网关才替换缓存，避免把好网关换成空壳。
  - **初始建洞失败不再判死隧道**：UPnP 映射建立失败由 `return err` 改为记日志后继续建洞，
    靠保活循环里每 1 分钟的映射检查重建形成自愈闭环；同时只在映射确实建成功后才登记退出删除。
    此前一旦洞曾活过（`everAlive`），调度器就按退避无限重启，旧网关 URL 又必然失败 —— 这正是截图里
    「重启 701 次」的根因。
  - 全局网关指针的读写改为加锁，避免重发现 goroutine 与隧道 goroutine 的数据竞争。

### 新增

- 单元测试：网关不可达错误识别、冷却期内的重发现抑制、初始 UPnP 失败隧道仍能打通
  （`TestUPnPInitialFailureNotFatal`）。

### 变更

- 版本号统一升至 0.7.5（后端、Windows 构建信息、前端侧栏），并重建 admin 的 dist；
  fpk manifest 的 `desc` / `changelog` 同步更新。

## 0.7.4 (2026-12-04)

飞牛 fnOS x86 应用包：`LinkStar-0.7.4-x86.fpk`

### 新增

- **备份与还原**（系统与管理 → 备份与还原）：一键把全部设置数据打包成 zip 保存到服务端 `data/beifen/`，列表可下载到本地留存或删除；也可上传此前的备份包还原设置。
  - 备份范围：`config/` 下全部设置 JSON（账号、STUN、DDNS、反代、证书、通知、首页、日志清理等）、`data/cert/`（含证书链、私钥、ACME 账户密钥）、`data/icon/` 与 `data/wallpaper/`；运行日志属临时数据不纳入。用动态遍历，新增配置模块自动纳入。
  - 安全：接口需登录；下载/删除用严格文件名白名单杜绝任意文件读取；还原先全量校验再落盘，拒绝 `../` 穿越、绝对路径、符号链接与非白名单目录，单包 200 MiB / 单文件 50 MiB 上限，写回用临时文件 + Rename 原子覆盖。
  - 还原后需重启 LinkStar 使全部模块配置生效（界面已提示）。
- **通知设置**（系统与管理 → 通知设置，原为占位页）：新增企业微信群机器人、钉钉群机器人（支持加签）、SMTP 邮件三种渠道，各有独立开关、配置项与「发送测试」按钮，共用一份支持 `#{key}` 占位符的消息模板。配置落盘 `config/notifyConfig.json`，密钥/密码只回「是否已配置」不回明文，保存时留空表示沿用旧值。
  - 触发点沿用现有 STUN 洞状态：公网地址变化时异步推送一次（每 25 秒的保活不重复刷屏），失败只记日志、不影响打洞主流程。
- **证书管理下载**：证书列表对已签发的证书新增「下载证书链」「下载私钥」按钮，导出实际生效的 PEM 文件；下载私钥前二次确认。接口需登录、路径只由服务端 ID 定位、内容须为合法 PEM、1 MiB 上限，防止被当成任意文件读取通道。
- **Home 搜索引擎排序**：设置 → 搜索里的搜索引擎列表新增上移/下移按钮，按显示顺序交换相邻项并调用后端 reorder 接口保存，失败自动回滚。首项禁用上移、末项禁用下移。

### 变更

- 版本号统一升至 0.7.4（后端、Windows 构建信息、前端侧栏），并重建 admin 的 dist。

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
