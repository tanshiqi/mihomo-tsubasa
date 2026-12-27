# Mihomo 的原生 Tsubasa 出站

本分支基于 [Mihomo v1.19.36](https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.36)，使用 [Tsubasa 312.25](https://github.com/AFK-in-RL/tsubasa/releases/tag/v312.25) 的 Go relay 接口。客户端由 Mihomo 直接建立 UDP 会话，无需运行 Yamabiko。构建版本为 `v1.19.36-tsubasa.312.25`。

## 构建与测试

在仓库根目录使用 Go 1.27.5 或更新版本。

```sh
./scripts/build-tsubasa.sh
shasum -a 256 -c bin/mihomo-tsubasa-linux-arm64.sha256
go test -race -tags with_gvisor ./adapter ./adapter/outbound ./component/dialer ./constant
```

默认生成 `bin/mihomo-tsubasa-linux-arm64`。在 Apple Silicon 上可运行 `GOOS=darwin ./scripts/build-tsubasa.sh` 生成 macOS ARM64 版本。脚本启用 `with_gvisor` 并关闭 CGO。用目标机器的 `-v` 检查版本，使用 `-t -d 测试目录` 验证目录中的 config.yaml。官方内核不识别此出站，更新内核前需保留相应分支和配置备份。

## 配置

[最小配置](examples/tsubasa.yaml) 仅用于独立测试。将示例的服务器和密码换成实际值。接入现有 Nikki 时只合并 proxies 下的节点，保留原有监听、规则和 Snell 节点。不要把示例的 MATCH 覆盖到现有配置。测试文件含密码时仅允许服务用户读取。

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| name、server、port、password | 必填 | 服务端地址、UDP 端口和密码需与服务端一致 |
| paths | 4 | 1 到 16 个 UDP 流，实际路径取决于网络 |
| mtu | 1452 | 外层最大报文预算，允许 1280 到 1500 |
| fec、obfs | true | 保持 FEC 开启。312.25 服务端自动识别客户端的 obfs 设置 |
| udp | false | 开启后通过 stream datagrams 转发 UDP，要求服务端支持 |
| interface-name、routing-mark、ip-version | 沿用 Mihomo | 出站接口、路由标记和服务器解析偏好 |

服务端使用同一版 tsubasa-tun。先为进程设置随机的 TSUBASA_PASSWORD，确认示例网段与主机路由不冲突，放行指定 UDP 端口并提供 TUN 权限。

```sh
tsubasa-tun -mode server -listen :15300 -tun-addr 10.9.0.1/24 -streams -fec
```

如果两台设备需要同时连接同一个服务端，请在服务端命令中加上 `-multi`。默认的单客户端模式下，新会话会替换旧会话。

TCP 使用 Streams，目标域名由服务器解析。UDP 使用单报文传输，超出当前会话报文上限会返回错误。每个 UDP 关联最多同时访问 128 个目标。此实现无需服务端开启 IP 转发。暂不支持 dialer-proxy 链式出站、原始 IP 隧道、fake TCP 或无 Streams 的服务端。

## 验证范围

已在 R4S 和 H68K 的 Nikki 环境验证节点连接，开启多客户端模式后，两台设备可同时连接同一服务端。尚未完成长期稳定性测试。

## 许可

Mihomo 使用 [GPLv3](LICENSE)。Tsubasa 使用 [PolyForm Noncommercial 1.0.0](https://github.com/AFK-in-RL/tsubasa/blob/v312.25/LICENSE)。本地构建仅供个人非商业测试，公开分发前需核对两者的许可条件。

Required Notice: Copyright 2026 AFK-in-RL (https://github.com/AFK-in-RL)
