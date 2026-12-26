# 小智 MQTT + UDP

原版 xiaozhi-esp32 固件的另一种接入方式：开机即连上 MQTT 并一直保持，每次对话再开一条 UDP 音频通道。好处是空闲的玩具也在线：App 和后台的控制立即生效，也能让它立即重启安装升级。WebSocket 照旧，两者按产品选择。协议以 `docs/reference/xiaozhi-esp32/` 的固件源码为准。

## 启用

1. 配置里打开监听（默认全关）：

   ```yaml
   mqtt:
     tls:
       listen: ":8883"
       public_address: "iot.example.com:8883"
       cert_file: /etc/aiiot/mqtt.crt
       key_file: /etc/aiiot/mqtt.key
     udp:
       listen: ":8884"
       public_address: ""   # 节点自己的公网 主机:端口
   ```

2. 产品设置 `protocol_config`：`aiiotd product set <产品key> --protocol-config '{"transport":"mqtt"}'`。默认 `websocket`。
3. 设备下次开机签到时拿到 `mqtt` 段（地址、client_id、用户名、密码、发布主题），改用 MQTT。

**单机**：防火墙开 TCP 8883（或 1883）和 UDP 8884。`public_address` 留空时，地址由 `http.public_url` 或签到请求的主机名推出。不要用 IPv6 地址：固件按第一个冒号切分。

**证书**：固件按设备内置的根证书校验，要用公开受信任的证书。固件按端口决定是否用 TLS 的逻辑在网络组件里，参考副本中没有（待真机核实），建议就用 8883。`mqtt.listen`（明文）只用于调试：凭据和音频密钥都是明文，且默认拒绝控制。

**集群**：每个 gateway 节点内嵌自己的 broker，节点间只走消息总线。MQTT 放在四层负载均衡后面（`public_address` 写均衡器地址）；UDP 不经均衡器，每个节点配置自己的 `mqtt.udp.public_address`（或 `node.advertise_host`）并单独开放端口。均衡器发 PROXY protocol（v1/v2）时把它的地址写进 `trusted_proxies`，否则所有设备会算作同一个来源，撞上 `connections_per_source`。各节点的 `security.jwt_secret` 必须相同。同一设备连到另一节点时，旧连接被关闭。

## 凭据与主题

- 密码是签到时签发的短期令牌，绑定租户、产品、设备和凭据代次；连接时核对设备当前状态，停用、重置、解绑、删除后失效，已建立的连接随之结束。
- 有效期 `mqtt.credential_ttl`（默认 7 天）只在连接时检查。**固件只在开机时取凭据**：长期不重启的玩具断线后如果已过期，要重启才能连上。
- 设备只能向 `devices/<client_id>/up` 发布。固件从不订阅，平台直接向连接写 `devices/<client_id>/down`。通配符、保留消息、遗嘱、`$SYS` 一律拒绝。
- 限制：总连接数（`gateway.max_connections`）、单一来源连接数、未登录连接数、登录超时、单包大小（`gateway.max_message_bytes`）、每设备消息和字节速率。

## UDP 音频与地址信任

- 每次对话一把新的 AES-128 密钥和随机 ssrc；只接收打开中的通道、包头合法且序号递增（窗口 32）的包。
- 下行地址：第一个被接收的包确定。之后，固件支持探测（`udp_probe`）时，只有带 HMAC 且序号更新的 PING 能移动它；不支持探测的旧固件，要同一新地址连续发来更新的音频包才跟随，每秒最多一次。
- 服务器只应答通过认证的 PING，应答与请求等长，不能用来放大流量。
- NAT 换了端口后，下行最多中断到下一次探测（约 15 秒）。

**能在链路上的人能做什么**（协议决定，平台改不了）：AES-CTR 没有认证。没有密钥读不到内容，但能丢包、截住并篡改比特、注入垃圾；如果知道某段明文（例如静音帧），能把它改成自选的语音，从而触发语音里的工具调用。抢先转发一个包可以把下行引到别处（收到的是密文）。另外固件的上行包头兼作 CTR 计数器，序号落在低位，长度和时间戳相同的相邻长包会复用部分密钥流，泄露两段明文的异或。MQTT 不加密时密钥直接暴露，上述保护全部失效。

## 文档与固件源码不一致处（以源码为准）

| 文档 | 源码 |
|---|---|
| `mqtt-udp_zh.md`：序号“容错处理：允许轻微跳跃” | 下行序号不大于上一个的一律丢弃，乱序即丢 |
| `mqtt_protocol.h` 定义了 90 秒的 ping 间隔常量 | 未使用，keepalive 默认 240 秒 |
| `mqtt-udp_zh.md`：服务端探测实现仍待完成；`mqtt-udp-probe_zh.md`：网关服务端已实现 | 指的是上游服务端；固件客户端已实现 |

另有一处**有意偏离** `mqtt-udp-probe_zh.md`：文档要求探测不得改变音频目的地址；平台允许通过认证且更新的 PING 改变，否则 NAT 重绑定后下行永远丢失。

后台的“在线调试”（[device-messages.md](device-messages.md)）同样适用：控制消息、连接、断开、拒绝标 `mqtt`，音频按 `udp` 计数。音频密钥、nonce 和签到下发的 MQTT 设置不会出现在流里。

## 尚未验证

没有用真实玩具验证过。需要核实：固件按端口选 TLS、4G 模组对密码长度（约 130 字符）的限制、空闲时收到 `mcp`/`reboot` 的实际表现、NAT 超时。

## 开发

```
aiiot-sim -transport mqtt -ota-url http://127.0.0.1:8080/d/<key>/xiaozhi/ota/ \
  -udp-loss 0.05 -udp-reorder 0.05 -udp-duplicate 0.05 -udp-rebind-after 10 -idle 1m
```

空闲连接的资源占用：`AIIOT_TEST_IDLE_TOYS=10000 go test -v -run IdleToys ./test/e2e/`。一台开发机上实测 1 万个空闲玩具：每个约 120 KiB 常驻内存、8 个 goroutine；据此推算 10 万个约需 12 GB。
