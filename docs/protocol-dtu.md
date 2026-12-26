# 透传 DTU 接入协议（版本 1）

面向网关固件开发。平台侧实现是协议适配器 `dtu`（`internal/gateway/protocol/dtu`），模拟器（`bin/aiiot-sim dtu`）按本文独立实现。

DTU 主动用 TCP（建议套 TLS）连到平台，发一行 JSON 证明身份；平台接受之后，这条连接就是通往 RS-485 总线的透明字节流，平台在上面当 Modbus RTU 主站轮询仪表。DTU 除了保活之外不解释、不改动任何字节。

## 安全说明（先读）

平台有两个监听端口，各自可选、可以同时打开：`dtu.tls.listen`（TLS，推荐）和 `dtu.listen`（明文）。两个端口上的协议完全相同，区别只在链路是否加密。

### 开场证明保护什么、不保护什么

开场行里的 HMAC 只认证**设备**、只在**建立连接的那一刻**：

- 保护：不持有密钥的人无法冒充一台 DTU 建立连接；截获的开场行不能重放。
- 不保护保密性：产品标识、序列号、仪表读数、写指令在明文链路上都能被看到。
- 不保护完整性：开场之后的字节没有任何签名。能改动链路的人可以篡改读数和写指令，或劫持已经建立的 TCP 连接，向总线发任意 Modbus 命令。

因此明文链路只应用于测试，或者放在运营商专网 / APN 专线、VPN 里面。

### 明文链路上默认禁止控制

平台记录每条设备连接是否加密。连接没有加密时，写属性、服务调用（包括对网关下挂仪表的）以及任何没有明确列为无害的下行消息默认被拒绝，错误代码 `link_not_encrypted`，总线上不发任何东西；采集、告警不受影响。排队中的指令在设备以明文连上时直接记为失败，不会重发。

确实由专网或 VPN 保护链路时，在**网关的产品**上显式放开（仪表自己的产品不起作用，因为链路是网关的）：

```sh
aiiotd product set <网关产品> --allow-plaintext-control      # 关闭：--allow-plaintext-control=false
```

改动立即生效，已经在线的连接也一样。

注意：这个开关管的是**平台自己发出的控制指令**。明文链路上的中间人仍然可以绕过平台、直接往连接里注入写指令；要防住这一点，只能用 TLS 或加密的专网 / VPN。

### TLS

```yaml
dtu:
  tls:
    listen: ":9501"
    cert_file: /etc/aiiot/dtu-cert.pem   # PEM，可带中间证书链
    key_file: /etc/aiiot/dtu-key.pem
    public_address: ""                   # 写进 DTU 的 主机:端口；空则由 http.public_url 推出
```

- 证书和私钥在启动时读取，读不到或不匹配则启动失败；换证书需要重启。
- 最低版本 TLS 1.2。握手与开场行共用 `dtu.hello_timeout`。
- TLS 只认证**服务器**，不要求客户端证书；设备仍然靠开场行里的 HMAC 证明身份，开场行的格式不变。
- 固件**必须校验服务器证书**（证书链和主机名或 IP）。不校验证书的 TLS 挡不住中间人，而平台无从知道固件有没有校验。
- 前面放四层负载均衡时要透传 TCP。均衡器发 PROXY protocol（v1/v2）时把它的地址写进 `dtu.trusted_proxies`：来自这些地址的连接必须先给出这个头（TLS 端口上在握手之前），单一来源的上限和日志按设备的真实地址算。在负载均衡上卸载 TLS、后端走明文的部署，平台看到的是明文链路（不支持由代理声明加密状态）。

## 身份与密钥

- 网关产品的开通方式必须是 `preregistered`（品类 `industrial_gateway` 默认如此）。没登记的设备一律拒绝；登记过的设备在第一次通过认证的连接时激活。
- DTU 的**设备号就是它的序列号**（1 到 32 个可打印 ASCII 字符）：`device add --product <网关产品> --key <序列号>`。
- 密钥是平台按（产品标识，序列号）从主密钥派生的 32 字节 HMAC 密钥，用 `aiiotd device serial-key --product <产品标识> --serial <序列号>` 打印，生产时烧进设备。它是秘密。
- 这把密钥没有“代号”：把设备的 `credential_epoch` 加一会永久吊销它，无法重新签发；要换密钥只能换序列号。停用设备（`disabled`）可以随时撤回。

## 开场

连接建立后，DTU 发**一行** UTF-8 JSON，以 `\n` 结尾，含换行最多 512 字节。整个开场（从 TCP 连上到平台读完这行并完成认证）限时 `dtu.hello_timeout`（默认 10 秒）。

```json
{"dtu":1,"product":"gw","serial":"SN-GW-1","ts":1798156800,"nonce":"9f2c...（16 到 64 个字符）","mac":"（64 个十六进制字符）"}
```

| 字段 | 含义 |
|---|---|
| `dtu` | 协议版本，固定 1 |
| `product` | 产品标识 |
| `serial` | 序列号（即设备号） |
| `ts` | DTU 当前时间，Unix 秒 |
| `nonce` | 每次连接新生成的随机串，16–64 个可打印 ASCII 字符，建议 16 字节随机数的十六进制 |
| `mac` | `HMAC-SHA256(密钥, 消息)` 的十六进制 |

消息是下面五段用单个换行符（0x0A）连接，末尾没有换行：

```
aiiot-dtu-hello-v1
<product>
<serial>
<ts 的十进制>
<nonce>
```

有自研固件、能升级自己的 DTU 另加下面几个字段（**不参与 `mac` 计算**；透传 DTU 不要带）：

| 字段 | 含义 |
|---|---|
| `upgrade` | 固定 1：接受固件升级消息 |
| `fw` | 主固件当前版本，点分整数，至多 32 字符 |
| `board` | 板型，至多 64 字符 |
| `components` | 可选，其他部件名到版本的对象，至多 4 个 |

平台要求 `ts` 与自己的时钟相差不超过 `dtu.clock_window`（默认 5 分钟）；同一台设备用过的 `nonce` 在窗口内再次出现即拒绝（集群内共享）。

DTU 发完这一行后**必须等平台的应答**，应答之前不要发任何字节。

## 应答

平台回一行 JSON。接受：

```json
{"dtu":1,"ok":true,"time":1798156801,"heartbeat_s":30,"proof":"（64 个十六进制字符）"}
```

- `heartbeat_s`：保活周期。
- `proof`：`HMAC-SHA256(密钥, "aiiot-dtu-accept-v1\n<自己发的 nonce>\n<time 的十进制>")`。DTU 应当校验，不符就断开（说明对端没有密钥）。
- **换行符之后的字节立刻就是总线数据**：平台的第一个 Modbus 请求可能和应答在同一个 TCP 包里。按换行切开，其后的字节原样发到 RS-485。

拒绝（之后平台关闭连接）：

```json
{"dtu":1,"ok":false,"error":"unauthorized","time":1798156801}
```

| `error` | 含义 | DTU 应当 |
|---|---|---|
| `bad_request` | 开场行不合格式或超长 | 停止重试，查固件 |
| `unauthorized` | 产品、序列号或 `mac` 不对，或设备未登记 | 以很长的间隔重试 |
| `forbidden` | 设备、产品或租户已停用，或该设备挂在别的网关下 | 以很长的间隔重试 |
| `clock` | 时钟超出窗口 | 用应答里的 `time` 校时后重连 |
| `replay` | nonce 用过了 | 换新 nonce 重连 |
| `unavailable` | 节点连接数已满或正在关闭 | 退避后重连 |
| `error` | 平台内部错误 | 退避后重连 |

重连一律用带随机抖动的指数退避。同一台设备的新连接会顶掉旧连接。

## 透明传输与保活

接受之后：

- 平台 → DTU 的每个字节原样发到 RS-485。除声明了 `upgrade` 的 DTU 会收到下面的升级消息外，**平台不会发任何别的东西**，包括对保活的回应。
- DTU → 平台的字节是总线上收到的数据，外加保活。

**保活**是固定的 4 个字节 `FF 48 42 0A`（`0xFF 'H' 'B' '\n'`），每 `heartbeat_s` 秒发一次。要求：

- 一次写完，不要拆开；
- 只能在两帧之间发：总线上至少静默了若干字符时间、没有正在转发的应答时。绝不能插在一帧中间。

平台怎样区分保活和 Modbus RTU 帧：从站地址只能是 1–247（248–255 保留），所以以 `0xFF` 开头的东西不可能是应答帧。平台只在“一帧可能开始的位置”识别保活；帧内部出现的 `FF 48 42 0A` 是数据。同一位置上单独的 `0xFF`（RS-485 收发切换常见的噪声）和 `0x00`（广播地址，不会出现在应答里）被丢弃。

**断线检测**：平台连续 `3 × heartbeat_s` 秒收不到任何字节就关闭连接（平台发出的请求不算）。`dtu.heartbeat` 不能超过 `gateway.idle_timeout` 的一半。DTU 侧依靠发送失败和 TCP keepalive 发现断线。

## 固件升级

只对开场声明了 `upgrade` 的 DTU。规则见 [firmware.md](firmware.md)。升级是控制：明文连接且产品未打开 `allow_plaintext_control` 时不发，记录保持 `pending`，原因 `insecure_link`。挂在网关下的设备不升级。

**平台 → DTU**：一行 `0xFF 'U' 'G' 空格 JSON '\n'`，在两个 Modbus 请求之间发出。DTU 按请求长度切分下行字节流，位于请求开头位置的 `0xFF` 表示这是平台消息：读到换行为止，不得发到总线。

```json
{"version":"2.0.0","component":"","url":"https://…","size":100000,"sha256":"…","force":false}
```

**DTU → 平台**：一行 `0xFF 'O' 'T' 空格 JSON '\n'`，含换行最多 256 字节，只能在两帧之间一次写完（同保活）。

```json
{"version":"2.0.0","component":"","state":"downloading","percent":40}
```

重装（版本号不变）时，装好后应当发 `succeeded`，否则只能记 `unverified`。

`state` 为 `downloading`、`failed`（可带 `error`）或 `succeeded`；`version` 和 `component` 必须与升级消息一致。

DTU 应当：校验长度与 SHA-256，不符报 `failed`；安装后重启，重新开场时在 `fw` 里报新版本（这就是成功）；**新镜像起不来、回滚到旧版本后，重连时必须发一条 `failed`**，否则平台只能等到超时记 `no_return`。`force` 为真时即使版本不更新也安装。收到同一升级两次时忽略第二次。

## 配置项

| 配置项 | 默认 | 含义 |
|---|---|---|
| `dtu.listen` | 空（关闭） | 明文监听地址，如 `:9500` |
| `dtu.public_address` | 空 | 写进 DTU 的 `主机:端口`；空则由 `http.public_url` 的主机和监听端口推出 |
| `dtu.tls.listen` | 空（关闭） | TLS 监听地址，不能与 `dtu.listen` 相同 |
| `dtu.tls.cert_file` / `dtu.tls.key_file` | 空 | 证书与私钥（PEM），开 TLS 监听时都必填 |
| `dtu.tls.public_address` | 空 | 同 `dtu.public_address`，用于 TLS 端口 |
| `dtu.hello_timeout` | 10s | 整个开场的时限 |
| `dtu.clock_window` | 5m | 允许的时钟偏差 |
| `dtu.heartbeat` | 30s | 保活周期，整数秒 |
| `dtu.reload_interval` | 15s | 在线网关重读下挂仪表清单的周期 |
| `dtu.connections_per_source` | 256 | 单个来源地址的连接上限。运营商 NAT 后面很多 DTU 会共用一个地址，要相应调大 |
| `dtu.trusted_proxies` | 空 | 发 PROXY protocol 头的均衡器地址或网段；前面有四层代理时要配，否则所有连接算作同源 |
| `dtu.max_opening` | 1024 | 尚未完成认证的连接上限 |

## protocol_config

保存时校验，错误信息指出是哪个点或哪个分组；未知字段会被拒绝。时长写成字符串，如 `"500ms"`、`"2s"`。

### 网关：链路设置

写在网关的**产品**上，可在单台网关**设备**上逐项覆盖。改动在 DTU 下次连接时生效。

```json
{"link":{"response_timeout":"2s","retries":1,"quiet_time":"1s","request_gap":"50ms","backoff_initial":"5s","backoff_max":"1m"}}
```

| 字段 | 默认 | 范围 | 含义 |
|---|---|---|---|
| `response_timeout` | 2s | 50ms–30s | 从发出请求到收完应答 |
| `retries` | 1 | 0–5 | 读请求无有效应答时的重试次数；写请求从不重发 |
| `quiet_time` | 1s | 10ms–30s | 请求失败后，总线要静默这么久才发下一个请求 |
| `request_gap` | 50ms | 0–5s | 两次交互之间的最小间隔 |
| `backoff_initial` | 5s | 100ms–1h | 不应答的仪表第一次探测的间隔 |
| `backoff_max` | 1m | 100ms–1h | 探测间隔每次翻倍，到此为止 |

### 仪表：点表

写在仪表的**产品**上（品类 `modbus_meter`，协议同为 `dtu`）。仪表的从站地址是下挂设备的 `address`（`1`–`247`）。仪表设备自身不需要配置。改动在 `dtu.reload_interval` 内生效。挂接仪表时（`device add --parent … --address …`）就会检查地址。

点表和物模型一起校验，所以要先用 `--model-file` 给出物模型，再存点表：

- 每个点的 `id` 必须是该产品物模型里的一个属性（物模型里可以有没有对应点的属性）。
- 类型要装得下读数：`bool` 点（线圈、离散输入、寄存器里的位）对应 `bool`；`float32`、`float64` 点，以及 `scale` 或 `offset` 带小数的整数点对应 `float`；其余整数点可对应 `float`、`int` 或 `enum`（如模式寄存器）。
- `access` 为 `rw` 的点，属性也必须是 `rw`。

```json
{
  "points": [
    {"id":"voltage","function":3,"address":0,"type":"uint16","scale":0.1},
    {"id":"current","function":3,"address":1,"type":"uint16","scale":0.01},
    {"id":"energy","function":3,"address":2,"type":"uint32"},
    {"id":"power","function":3,"address":4,"type":"float32"},
    {"id":"setpoint","function":3,"address":10,"type":"uint16","scale":0.1,"access":"rw","min":0,"max":100},
    {"id":"relay","function":1,"address":0,"type":"bool","access":"rw"},
    {"id":"temperature","function":4,"address":0,"type":"int16","scale":0.1}
  ],
  "poll_groups": [
    {"name":"fast","interval":"5s","points":["voltage","current","power","relay"]},
    {"name":"slow","interval":"1m","points":["energy","setpoint","temperature"]}
  ],
  "max_gap": 0,
  "max_registers": 125
}
```

与这类点表对应的物模型示例见 `docs/quickstart.md` 的“一个工业网关从零到告警”。

点的字段：

| 字段 | 含义 |
|---|---|
| `id` | 属性 id，产品内唯一，可打印 ASCII，不含 `=` |
| `function` | 读功能码：1 线圈、2 离散输入、3 保持寄存器、4 输入寄存器 |
| `address` | 协议地址，从 0 起（不是手册里常见的 4xxxx 写法） |
| `type` | `bool`、`int16`、`uint16`、`int32`、`uint32`、`int64`、`uint64`、`float32`、`float64`。功能码 1、2 只能是 `bool` |
| `byte_order` | 寄存器内的字节序，`big`（默认）或 `little` |
| `word_order` | 多寄存器值的寄存器顺序，`big`（默认，高位在前）或 `little` |
| `scale` / `offset` | 工程值 = 原始值 × `scale` + `offset`；默认 1、0 |
| `bit` | 寄存器里的 `bool` 必填，0 为最低位（在字节序换算之后） |
| `access` | `r`（默认）或 `rw`；只有功能码 1、3 可以写 |
| `write_function` | 线圈 5（默认）或 15；寄存器 6（单寄存器默认）或 16（多寄存器默认） |
| `min` / `max` | 写入限值（工程值），只对可写的数值点 |

- `poll_groups`：名称、周期（500ms–24h）、成员。不在任何分组里的点不轮询（可以只用于写）。
- `max_gap`：合并读取时最多顺带读多少个不需要的寄存器（或位），默认 0 只合并相邻的。有些仪表读到未映射地址会回异常，不要随便调大。
- `max_registers`：单个请求的寄存器上限（仪表限制），默认 125。

## 平台的轮询行为

- 一条总线同时只有一个请求。按功能码和长度字段切出应答并校验 CRC，不依赖帧间隔。
- 同一功能码、相邻的寄存器合并成一个请求；多寄存器的值不会被拆开。
- 调度按到期时间先后（最早到期优先），所有仪表公平轮转；写指令插到轮询前面。
- 超时、CRC 错误或不相符的应答之后，先把链路读到静默 `quiet_time` 再发下一个请求。
- 读请求重试 `retries` 次仍无有效应答：该仪表所有点以质量 `bad` 上报，并报告它不应答（`presence`）；之后只按退避间隔发一个探测请求（不重试），应答后恢复轮询。
- 异常响应说明仪表在线：该请求涉及的点记为 `bad`，仪表不算掉线。
- 一轮在周期内做不完，计入指标 `aiiot_dtu_cycle_overruns_total`，下一轮立即开始，错过的不补。
- 网关在线期间新增或修改的仪表，在 `reload_interval` 内开始轮询。注意平台运行时对下挂清单另有最长 1 分钟的缓存：在**同一地址**上换一台设备后，最多 1 分钟内读数可能仍记在旧设备上。
- 在线状态会周期性重复上报，使用方应把它当作状态而不是事件。

**Modbus RTU 的固有限制**：应答里没有事务号，只能按地址、功能码和长度匹配。迟到的应答只要在“超时 + 静默期”之内到达就会被丢弃；比这更晚、且恰好下一个相同形状的请求已经发出时，无法分辨。移动网络时延大时应加大 `response_timeout` 和 `quiet_time`。

## 写指令

`aiiotd device write <设备 id 或设备号> --set 属性=值 [--set …] [--ttl 24h]` 把指令存库；网关在线时最迟 `gateway.command_check_interval`（默认 15 秒）后下发，否则在下次连接时下发。结果记在待下发指令上。

- 先校验全部属性：不存在、只读、超出限值、类型不对、不能按 `scale` 精确表示的值，整条指令拒绝，总线上不发任何东西。
- 按属性 id 顺序逐个写，写后回读；回读一致才算成功，否则指令失败并写明读到了什么。失败即停止，之前写成功的会在错误信息里列出。
- 写请求没有应答时仍然回读，以回读结果为准；写请求不会重发。
- 寄存器里的单个位用“读—改—写—回读”完成，只核对该位。它不是原子的：仪表自己在两步之间改了同一寄存器的其他位会被覆盖。
- 排队超过 20 秒仍轮不到总线的写会被放弃。

网关在线且链路没有加密、网关产品也没有放开时，`device write` 当场报错（不入库）；设备离线时照常入库并提示，之后若以明文连上则指令失败。

错误代码：`link_not_encrypted`（链路没有加密）、`unknown_device`、`unknown_property`、`read_only`、`invalid_value`、`out_of_range`、`exception`、`no_answer`、`mismatch`、`bus_busy`。

## 指标

`aiiot_dtu_requests_total{kind}`、`aiiot_dtu_timeouts_total`、`aiiot_dtu_exceptions_total{code}`、`aiiot_dtu_crc_errors_total`、`aiiot_dtu_bad_responses_total`、`aiiot_dtu_drained_bytes_total`、`aiiot_dtu_cycle_overruns_total`、`aiiot_dtu_connections_refused_total{reason}`。标签取值都是有限的。
