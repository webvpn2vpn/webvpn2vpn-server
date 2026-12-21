> **WebVPN2VPN · 服务端（内网主机端）**
> 项目主页：https://github.com/webvpn2vpn/webvpn2vpn-manifest

# webvpn-vless-toolkit

通过校园 WebVPN 的 WebSocket 通道访问内网 VLESS 服务的最小工具集。

这个仓库只包含**通用、可复用的部分**：一个管理 sing-box VLESS+WebSocket 配置的 Go 管理页、服务端/客户端配置模板和部署说明。不同学校的 WebVPN 登录方式、Cookie 名称、地址改写规则都不同，所以这里不包含自动登录脚本、学校专用参数、真实配置或成品客户端，需要使用者按自己学校的情况手动接入。

> 仅用于本人账号、本人设备和自建服务，并遵守所在学校的网络使用规定。

## 前提

1. 学校的 WebVPN 能访问你部署在校园网设备上的普通网站，目标地址是校园网分配给该设备的 IP。
2. 该 WebVPN 会把 WebSocket 的升级请求（`Upgrade: websocket`）转发到内网目标，而不仅仅是普通 HTTP 请求。可以用自己写的测试页或浏览器开发者工具确认：从校外发起连接后能得到 `101 Switching Protocols`，并正常收发消息。
3. 你已经在某个内网主机上准备好一个可用的 sing-box VLESS+WebSocket 入站。项目不会自动绕过学校的登录界面、验证码或二次验证。

## 目录

```text
.
├── vless-admin/                  # Go 管理页源码与测试
├── examples/
│   ├── sing-box-server.json      # 服务端配置模板
│   ├── sing-box-client.json      # 客户端配置模板（手动填 Cookie 和路径）
│   ├── vless-admin.json.example  # 管理页认证配置示例
│   └── init.d/sing-box-ws        # OpenWrt procd 服务脚本示例
├── LICENSE
└── README.md
```

## 服务端

把 `examples/sing-box-server.json` 复制为 `/etc/sing-box-ws-config.json`，至少替换：

- `users[0].uuid`：新生成的 VLESS UUID，不要使用示例 UUID；
- `listen_port`：需要监听的高位端口，默认示例是 `12333`；
- `transport.path`：WebSocket 路径，默认示例是 `/tunnel`。

sing-box 的监听端口只需要能从校园网侧访问，不要把该高位端口直接暴露到公网。示例配置里没有给入站配置 TLS 终止：通常由学校 WebVPN 提供外侧 TLS，客户端连接到 WebVPN 域名，而 WebVPN 再把 WebSocket 转发到这里。请先确认自己学校的网关行为。

可选地安装 OpenWrt 服务脚本（其他系统按自己的进程管理方式调整）：

```sh
cp examples/init.d/sing-box-ws /etc/init.d/sing-box-ws
chmod 0755 /etc/init.d/sing-box-ws
/etc/init.d/sing-box-ws enable
/etc/init.d/sing-box-ws start
```

脚本默认假设二进制在 `/usr/bin/sing-box`，配置在 `/etc/sing-box-ws-config.json`；路径不同就修改脚本顶部的变量。

## 管理页 `vless-admin`

`vless-admin` 会读取并修改 sing-box 配置里的第一个入站，包括监听端口、WebSocket 路径和用户 UUID；保存时会先校验，再原子写入配置，并调用配置的服务脚本重启：

- 用户名不能重复，UUID 必须合法且不能重复；
- 至少保留 1 个用户，最多 32 个；
- 端口范围 1024–65535，不能和管理页监听端口冲突；
- WebSocket 路径必须以 `/` 开头，不能包含 `..`。

### 编译

需要 Go 1.22 或更新版本：

```sh
cd vless-admin
go test ./...
go build -o vless-admin .
```

没有第三方依赖，可以交叉编译到常见目标，例如：

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags="-s -w" -o vless-admin .
```

### 配置认证

复制认证示例并设置一个自己的密码：

```sh
install -d /etc/vless-admin
install -m 0600 examples/vless-admin.json.example /etc/vless-admin.json
```

`/etc/vless-admin.json`：

```json
{
  "user": "admin",
  "password": "替换成自己的管理密码"
}
```

管理页使用 HTTP Basic 认证。默认监听 `127.0.0.1:8088`，需要从局域网访问时显式指定 LAN 地址，不要监听 `0.0.0.0` 或公网地址：

```sh
./vless-admin \
  -config /etc/sing-box-ws-config.json \
  -service /etc/init.d/sing-box-ws \
  -auth /etc/vless-admin.json \
  -listen 192.168.1.10:8088 \
  -webvpn-host webvpn.example.edu.cn \
  -target-ip 10.0.0.10
```

参数说明：

| 参数 | 默认值 | 用途 |
|---|---|---|
| `-config` | `/etc/sing-box-ws-config.json` | sing-box 配置路径 |
| `-service` | `/etc/init.d/sing-box-ws` | 接受 `start`、`restart`、`stop` 的服务脚本 |
| `-auth` | `/etc/vless-admin.json` | Basic 认证账号密码文件 |
| `-listen` | `127.0.0.1:8088` | 管理页监听地址 |
| `-webvpn-host` | 空 | WebVPN 域名；写入客户端导入链接和页面「客户端参数」卡片，可被设置文件覆盖 |
| `-target-ip` | 空 | 内网主机校园网 IP；不填时列出本机检测到的地址，导入链接改用首个可用 IPv4 地址；可被设置文件覆盖 |
| `-settings` | `/etc/vless-admin-settings.json` | 面板保存的客户端参数（`webvpn_host`、`target_ip`）JSON 文件 |

启动时若 `-settings` 指定的文件存在且可解析，其中非空字段会覆盖 `-webvpn-host`、`-target-ip` 启动参数；字段为空则沿用启动参数。文件不存在、无法读取或 JSON 损坏时忽略设置文件（损坏/读取失败会记录日志），仍使用启动参数。

管理页打开后可以查看服务状态、监听端口、WS 路径、用户列表、各网卡 IPv4 地址；修改端口或路径、增删用户并保存时会自动重启服务并等待新端口开始监听。

页面卡片顺序为：顶部服务状态、「客户端参数」、「账号管理」（含「分享全部账号」）、「服务端配置」、「服务控制」：

- **客户端参数**：WebVPN 域名和内网主机 IP 是输入框，可直接修改后点击「保存」；WS 端口、WS 路径、VLESS UUID 只读展示。保存调用 `POST /api/settings`，成功后持久化到 `-settings` 文件并立即刷新所有账号与分组的二维码、导入链接。
- **账号管理**：每个账号一张卡片，展示名称、UUID、二维码和单设备导入链接，提供「复制 UUID」「复制导入链接」、编辑名称/UUID、重新生成 UUID（页面生成 UUID v4）、删除（至少保留 1 个账号）；顶部「+ 添加账号」，修改后点击「保存账号并重启」调用 `POST /api/users` 校验并重启服务。二维码由页面内联脚本在浏览器本地生成，不加载外部脚本或图片；未配置 WebVPN 域名或内网主机地址（或暂无可用账号）时提示缺参，不生成二维码与链接。
- **分享全部账号**：填写分组名称（默认「全部设备」，留空回退「全部设备」）后点击「生成分组二维码」，按分组格式生成二维码、链接和「复制分组链接」按钮；缺 WebVPN 域名、内网主机地址或暂无账号时给出提示不生成。
- **服务端配置 / 服务控制**：修改监听端口、WS 路径并重启，或启动/重启/停止服务。

单设备导入链接为 `webvpn2vpn://device?v=1&name=<name>&portal=<portal>&host=<host>&port=<port>&path=<path>&uuid=<uuid>`：查询参数顺序固定，字段值按 UTF-8 百分号编码，只保留 `A-Z a-z 0-9 - . _ ~`，空格编码为 `%20`；链接不包含路由模式与网段。

分组导入链接为 `webvpn2vpn://group?v=1&name=<groupName>&devices=<devices>`：`devices` 是紧凑 UTF-8 JSON 数组的 base64url（RFC 4648 §5，无填充），数组元素为 `{name,portal,host,port,path,uuid}`，键顺序固定，至少 1 台设备；分组名为 UTF-8 百分号编码，空名回退「全部设备」。

### HTTP 接口

除管理页静态页外，所有接口都由 HTTP Basic 认证保护；写接口还要求 `X-Requested-With: vless-admin` 请求头，非 POST 返回 405、缺请求头返回 403、未认证返回 401。

- `GET /api/status`：返回服务状态、用户、地址、`webvpn_host`、`target_ip`、`imports` 与 `group_import`。`imports` 始终为数组，每项 `{name, uuid, link}`，与用户列表顺序一致。`group_import` 为 `{name, link, count}`，默认分组名「全部设备」，由当前用户列表和 portal/host/port/path 生成；未设置 `-webvpn-host`、没有可用的内网主机 IP 或没有账号时 `imports` 为空数组、`group_import` 为 `null`。可选查询参数 `group_name=<分组名>` 生成指定分组名的 `group_import`（留空或缺省时回退「全部设备」），不写入记录，其余字段不变。
- `POST /api/users`：请求 `{"users":[{"name":"…","uuid":"…"}]}`，校验后保存 sing-box 配置并重启服务，返回更新后的状态。
- `POST /api/settings`：请求 `{"webvpn_host":"…","target_ip":"…"}`。`webvpn_host` 会去除首尾空白、`http://`/`https://` 前缀、末尾 `/` 并转小写，须匹配 `^[a-z0-9.-]+(:\d+)?$` 且非空；`target_ip` 须非空并匹配 `^[A-Za-z0-9.:\-]+$`，纯数字和点组成的 IPv4 须为合法 IPv4 地址；非法 JSON 或字段格式返回 400 与中文错误信息且不修改设置。合法时以临时文件加改名方式原子写入 `-settings` 文件（权限 0600）并更新内存中的生效值，返回更新后的完整状态（含新的 `imports`、`group_import`）。

如果不想部署管理页，也可以直接手改 sing-box 配置并重启服务；管理页只是减少 SSH 改 JSON 的操作。

## 客户端手动接入

### 准备连接参数

除了服务端配置里的内网主机校园网 IP、WS 端口、WS 路径和 VLESS UUID，还需要从学校 WebVPN 取得两样东西：

1. **WebSocket 转换后的路径**：不同 WebVPN 实现不一致。请在浏览器登录后，用开发者工具查看 WebSocket 请求的 URL，或者按自己学校网关注入的脚本分析出规则。不要把示例或别人的路径直接套用。
2. **有效的 WebVPN 会话 Cookie**：在浏览器登录 WebVPN 后，从开发者工具的请求头里复制对应 Cookie，填入客户端模板的 `Cookie` 字段。Cookie 会过期，过期后需要重新获取。

### 使用 sing-box 客户端

把 `examples/sing-box-client.json` 复制到本机，替换以下值：

- `server` 和 `tls.server_name`：学校 WebVPN 域名；
- `uuid`：服务端配置里的 VLESS UUID；
- `transport.path`：上一步分析出的 WebSocket 转换路径，保持 `/` 开头；
- `transport.headers.Cookie`：学校 WebVPN 的有效会话 Cookie。

模板会在本机启动一个仅监听 `127.0.0.1:10808` 的 SOCKS5 入站。先确认浏览器或终端的代理可以访问内网设备，再考虑是否需要 TUN、全局路由或自动刷新 Cookie。

### 使用 v2rayN / 其他图形客户端

如果你使用 v2rayN 等客户端，而它的标准 VLESS 配置界面无法填写自定义 `Cookie` 请求头，可以用它的「自定义配置」功能加载等价于上面模板的完整 Xray JSON。要开 TUN 模式时，TUN 入站、DNS 和路由规则也要写在自定义 JSON 里，不能指望客户端自动补齐；同时关闭「绕过局域网」，否则目标内网私有地址可能不会进入隧道。注意不同版本字段可能有差异，以所用客户端与内核的文档为准。

## 许可

本项目使用 [GPL-3.0](LICENSE)。

仓库只提供通用管理页和配置模板；使用前请先确认自己学校 WebVPN 是否支持 WebSocket 转发，以及是否符合学校的使用要求。
