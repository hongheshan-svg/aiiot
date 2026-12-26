# 快速开始：在一台机器上让玩具开口说话

单机模式只需要一个二进制，数据放在一个目录里（SQLite、内嵌消息总线、本地文件）。没有厂商账号时，先看最后一节“演示版”。

## 1. 构建

前提：Go 1.27、C 工具链、libopus（macOS：`brew install opus pkg-config`）；`make build` 还要 Node 22.12 以上和 pnpm，用来编译网页控制台。

```sh
make build    # bin/aiiotd，带网页控制台
make sim      # bin/aiiot-sim，设备模拟器
```

控制台编译在二进制里，服务启动后在 `http://<地址>:8080/admin/`（访问 `/` 也会跳过去）；用第 9 节建的后台账号登录。路径和开关是配置项 `console.path`、`console.enabled`。没有 Node 时可以直接用 `go build ./cmd/aiiotd`，得到的服务不带控制台，`/admin/` 会说明这一点。放在反向代理后面时，代理要把这个路径和 `/api/` 原样转给服务（不支持给它们另加路径前缀）。

## 2. 约定

- 运维命令（`setup`、`credential`、`device` 等）直接读写数据库，服务运行时也能执行。
- **运维命令和服务必须用同一份配置**：同一个 `--config`，或同样的 `AIIOT_*` 环境变量。默认数据目录是当前目录下的 `./data`，所以请在同一个目录里执行。数据库不存在时，除 `setup` 和 `tenant create` 外的命令会直接报错。
- 首次运行会在数据目录生成 `secrets.json`（主密钥和签名密钥）。**务必备份**：丢了主密钥，库里的厂商密钥无法解开，按序列号派生的设备密钥也会改变。
- 每个命令都支持 `--json`。结果输出到标准输出，提示和告警输出到标准错误。

## 3. 初始化

真机要能访问服务，所以先把下发给设备的地址设成本机在局域网里的地址（用模拟器且在同一台机器上可以跳过）：

```sh
export AIIOT_HTTP__PUBLIC_URL=http://<本机局域网地址>:8080
bin/aiiotd setup --locale zh-CN
```

`setup` 一步建好租户、品牌、产品（协议 `xiaozhi`，能力 `voice`）、默认角色和音色，打印这款产品的签到地址：

```text
<public_url>/d/<产品标识>/xiaozhi/ota/
```

默认音色是豆包合成 2.0 的 `zh_female_vv_uranus_bigtts`，可用 `--voice-provider`、`--voice-id` 换掉。角色没有指定语言时跟随设备上报的语言。

## 4. 配置厂商

控制台“服务配置”页可以完成这一节的全部事情，并能测试连接，见 [services.md](services.md)。下面是命令行的做法。

语音识别、大模型、语音合成各要一份凭据。密钥只从环境变量（`--secret-env 变量名`）或标准输入（`--secret-stdin`）读取，不要写在命令行里；入库前用主密钥加密，任何命令都不会回显。非敏感设置用 `--settings '<JSON>'` 或 `--settings-file <文件>`。

同一“种类 + 名称”再执行一次 `credential set` 是更新：不给设置或密钥时保留原值（换了 `--provider` 则原密钥作废）。`--default` 表示作为本租户该种类的默认配置；`--language zh-CN` 可限定它用于哪些语言。

### 4.1 豆包语音识别与合成

两者都在火山引擎开通。密钥和设置取决于用的是哪种控制台：

| 控制台 | 密钥 | 设置 |
| --- | --- | --- |
| 新版 | API Key | 不需要 `app_id` |
| 旧版（按应用） | 应用的 Access Token | `{"app_id":"<应用 ID>"}` |

```sh
read -rs DOUBAO_KEY && export DOUBAO_KEY   # 输入密钥，不回显、不进命令历史
bin/aiiotd credential set --kind asr --provider doubao --name doubao-asr --default --secret-env DOUBAO_KEY
bin/aiiotd credential set --kind tts --provider doubao --name doubao-tts --default --secret-env DOUBAO_KEY
```

常用的可选设置（完整说明见 `internal/capability/voice/asr/doubao`、`tts/doubao` 的包注释和 `Config`）：

- `resource_id`：模型与计费项。识别默认 `volc.seedasr.sauc.duration`，合成默认 `seed-tts-2.0`；要和账号开通的一致，音色也要属于同一代模型。
- 识别：`end_window_ms`（多长静音算一句说完，默认 800）。

### 4.2 大模型（二选一）

**Anthropic**：密钥是 API Key。设置都可省略：`model`（默认 `claude-opus-5-6`）、`effort`（默认 `low`）、`max_tokens`、`base_url`。默认模型要求账号开启 30 天数据保留（符合零保留条件的账号除外），且服务器能访问其 API。

```sh
read -rs MODEL_KEY && export MODEL_KEY
bin/aiiotd credential set --kind llm --provider anthropic --name claude --default --secret-env MODEL_KEY
```

**OpenAI 兼容接口**（豆包方舟、通义、DeepSeek 等）：`base_url`（接口根地址，程序在后面拼 `/chat/completions`）和 `model` 必填；密钥是该厂商的 API Key，自建服务不需要密钥时可以不给。

```sh
bin/aiiotd credential set --kind llm --provider openai_compat --name ark --default \
  --settings '{"base_url":"https://<厂商接口地址>/v1","model":"<模型或接入点 ID>"}' \
  --secret-env MODEL_KEY
```

其他可选项（`max_tokens_field`、`extra_body`、`omit_stream_options` 等）见 `internal/capability/voice/llm/openaicompat` 的 `Config`。

**会思考的模型**：有些模型先推理、后回答。推理内容不会被念出来，不会存进对话记录，也不会写进日志。模型在 `voice.reply_timeout`（默认 10s）内没有任何动静，玩具就道歉；看到它在推理时放宽到 `voice.thinking_timeout`（默认 20s，从孩子最后一次听到话算起）。超过后和超时一样处理。想让回答快一些，可以用 `extra_body` 等设置关掉或压低思考。

### 4.3 厂商地址必须是公网地址

`base_url`、`endpoint` 由租户设置，因此服务端在建立连接时检查解析出来的实际地址：回环、私有网段、链路本地（含云主机元数据地址）、运营商级 NAT、组播等非公网地址一律拒绝；本机任一网卡上的地址（即使是公网地址）同样拒绝；端口只允许 443。重定向不跟随，也不使用 `HTTPS_PROXY` / `HTTP_PROXY`（经代理时地址由代理解析，无法检查）。

两项设置在此基础上收紧或放宽（环境变量 `AIIOT_VOICE__BLOCKED_VENDOR_NETWORKS`、`AIIOT_VOICE__EXTRA_VENDOR_PORTS`，逗号分隔）：

```yaml
voice:
  blocked_vendor_networks: []  # 默认空。另外拒绝的网段或地址
  extra_vendor_ports: []       # 默认空。443 之外允许的端口，如 [8443]
```

服务端只知道本机网卡上的地址。能通到本机或内网、却不在网卡上的地址（云主机经 NAT 映射的公网地址、负载均衡地址、使用公网段或全球单播 IPv6 的内网、自建 NAT64 前缀）需要写进 `blocked_vendor_networks`。

厂商的响应也有大小上限，超过即结束该次请求并记录是哪一项：模型每次回复整个响应 16 MiB、单个事件 1 MiB、文字与工具参数各 256 KiB、工具调用 64 个；识别单条消息 1 MiB、单个连接 16 MiB；合成单条消息 4 MiB、单次回复音频 10 分钟（按请求的采样率折算，连接另留八分之一加 1 MiB 的帧开销）；错误响应体 64 KiB。推理内容只在一轮对话的工具调用往返中原样带回厂商（有些厂商要求如此），不播报、不保存、不写日志，每轮最多保留 1 MiB。

模型服务器在自己的内网、必须经代理访问厂商，或本机装了返回假地址（常见为 `198.18.0.0/15`）的透明代理时，在配置里打开：

```yaml
voice:
  allow_private_vendor_addresses: true   # 或环境变量 AIIOT_VOICE__ALLOW_PRIVATE_VENDOR_ADDRESSES=true
```

打开后不再检查地址和端口（上面两项随之失效），并使用环境变量里的代理；所有能设置厂商地址的租户管理员都能借此让服务端访问内网，只在信任他们时打开。演示构建（`-tags=demo`）总是打开。识别与合成的 `endpoint` 不论是否打开，明文 `ws` 都只允许回环地址。

`credential set` 只检查设置是否完整，不会调用厂商；密钥填错要到第一次对话时才会在服务日志里报出来。

## 5. 启动

```sh
bin/aiiotd serve
```

监听 `:8080`（设备用）和 `127.0.0.1:9090`（运维指标）。改配置用 `--config`，示例见 `deploy/standalone/aiiot.yaml`。

## 6. 接入设备并激活

**真机**：把固件的 OTA 地址设为 `setup` 打印的签到地址（编译时的 `CONFIG_OTA_URL`，或设备里保存的 OTA 地址设置），配网后开机。

**模拟器**：

```sh
bin/aiiot-sim --ota-url '<签到地址>' --lang zh-CN --wav sample.wav --out reply.wav --expect stt,llm,tts,audio
```

`--wav` 是一段 16 位 PCM 的录音（真实的语音识别需要真的话音；不给则发一秒提示音，只适合演示版）。回复音频写到 `reply.wav`。

设备第一次签到会得到 6 位激活码（真机播报并显示，模拟器打印在标准错误）。在另一个终端里确认：

```sh
bin/aiiotd device confirm <激活码>
bin/aiiotd device list    # id、产品、设备号、状态、在线、最近一次签到、固件版本、序列号
```

这样激活的设备没有主人；App 绑定接口完成后，用户在 App 里输入激活码即可。激活码默认 10 分钟有效。

### 玩具走未加密连接时，控制默认被拒绝

按上面的步骤，玩具用 `ws://`（不加密）连接：对话和播音照常，但改属性（如音量）和调用工具（App 里的功能、对话中让玩具执行工具）默认都会被拒绝，错误码 `link_not_encrypted`。本地联调时可以对这款产品放开（`<产品标识>` 是签到地址里 `/d/` 后面的那一段）：

```sh
bin/aiiotd product set <产品标识> --allow-plaintext-control
```

注意：放开之后，链路上的任何人都能伪造或篡改发给玩具的指令。只用于本地联调，或链路另由专网、VPN 保护的场合。

正式部署通常让玩具经反向代理走 `wss://`。必须把代理的地址填进 `xiaozhi.trusted_proxies`，并让代理设置 `X-Forwarded-Proto`：平台只相信登记过的代理，没登记时会把连接当成未加密，**所有玩具的控制都会被拒绝**。服务日志里的拒绝告警会提示这种情况。

## 7. 对话

真机唤醒后直接说话；说话中可以随时打断。模拟器用 `--mode manual|auto|realtime` 选聆听模式，`--turns` 定轮数，`--abort-after 1s` 模拟打断。

## 8. 常见的其他操作

```sh
# 另建角色和音色，设为产品的默认角色
bin/aiiotd voice create --name 温柔女声 --provider doubao --voice-id <厂商音色 ID> --language zh-CN
bin/aiiotd agent create --name 小星 --persona-file persona.txt --voice <音色 id>
bin/aiiotd product set <产品标识> --agent <角色 id>

# 多个品牌时
bin/aiiotd tenant create --name <名称> --slug <短名>
bin/aiiotd product create --tenant <短名> --name <产品名>
```

`product create` 按品类（`--category`，默认 `ai_toy`）取协议、能力和开通方式，可用 `--protocol`、`--capability`、`--provisioning` 覆盖；`generic` 品类没有默认协议，必须给 `--protocol`。`voice create` 必须给 `--language`。

### 预登记设备、分组与网关下挂

开通方式为 `preregistered` 的产品，设备由运维先登记，签到不会创建设备，也没有激活码。小智设备登记后第一次签到就会激活（产品打开了密钥证明时要先通过证明）；没登记的设备签到返回 403：

```sh
bin/aiiotd product create --name 电表 --key meter --category generic --protocol <协议名> --provisioning preregistered
bin/aiiotd group create --name 一号厂区 --kind site        # 打印分组 id；--parent 建子分组
bin/aiiotd group list
bin/aiiotd device add --product meter --key gw-01 --serial <序列号> --group <分组 id>
bin/aiiotd device add --product meter --key m-01 --parent gw-01 --address 1
bin/aiiotd device set <设备 id 或设备号> --name 总表 --group <分组 id>    # --group "" 移出分组
bin/aiiotd product set meter --protocol-config-file registers.json
```

`--protocol-config`、`--protocol-config-file` 给协议适配器的配置（JSON 对象），保存前由适配器检查；`--config` 仍然是服务的配置文件。设备号的写法也由适配器决定：小智设备必须是 MAC，大写会转成小写。

`product create` 和 `product set` 把产品标识打印到标准输出，把设备的接入方式（小智是签到地址 `check_in_url`）打印到标准错误；适配器没有可说明的就不打印。加 `--json` 时两者在同一个对象里。

挂在网关下的设备（`--parent`、`--address`）自己不能连接，由网关代它上报和接收指令。

### 设备数据与阈值告警

设备自己的产品能力清单里有 `telemetry` 时（下挂设备看下挂设备的产品，不看网关的），它上报的属性会被记录。属性要先在产品的物模型里声明（格式见 `docs/domain-model.md`）；品类没有给出的，用 `--model-file` 提供，`-` 表示标准输入：

```sh
bin/aiiotd product create --name 电表 --key meter --category generic --protocol <协议名> --provisioning preregistered --capability telemetry --model-file model.json
bin/aiiotd product set meter --model-file model.json     # 整体替换物模型
bin/aiiotd device data m-01                               # 最新值
bin/aiiotd device data m-01 --property voltage --limit 20 # 最近 20 个样本
bin/aiiotd device data m-01 --property voltage --from 2026-01-02T00:00:00Z --bucket 15m
bin/aiiotd alarm-rule create --product meter --property voltage --op '>' --threshold 240 --clear 235 --severity critical
bin/aiiotd alarm-rule list                                # delete <id> 删除
bin/aiiotd alarm list --active
bin/aiiotd alarm ack <告警 id> --by <处理人>
```

### 要求设备出示密钥证明（默认关闭）

设备号（MAC）不是秘密。量产时给每台玩具烧录序列号和密钥，并在产品上打开开关后，没有通过证明的设备拿不到激活码和令牌：

```sh
bin/aiiotd product set <产品标识> --require-proof      # 关闭：--require-proof=false
bin/aiiotd device serial-key --product <产品标识> --serial <序列号>
```

`serial-key` 打印 32 字节密钥的十六进制，供工厂工具烧进芯片（ESP32 的 eFuse HMAC key 0，序列号写入 eFuse 用户数据区；烧录不可撤销）。**它是秘密**，只输出到标准输出，不要写进日志或工单。模拟器用 `--serial-number` 加环境变量 `AIIOT_SIM_HMAC_KEY` 扮演这样的设备。

打开开关之前已经激活的设备不受影响。

## 一个工业网关从零到告警

用模拟器扮演一台透传 DTU 和它后面的两块电表：建产品、登记设备、设阈值、看到告警，再下发一条写指令。接入协议、点表写法和轮询行为见 [protocol-dtu.md](protocol-dtu.md)。DTU 监听默认关闭。这里用 TLS 监听（`dtu.tls.listen`）和一张自签名证书：平台默认拒绝在没有加密的连接上下发写指令。

前提：`make build sim`。下面要用三个终端，都在仓库根目录；每个终端都先设同一个数据目录。默认端口是 8080（HTTP）、9090（运维）、9500（DTU），被占用时用 `AIIOT_HTTP__LISTEN`、`AIIOT_OPS__LISTEN`、`AIIOT_DTU__TLS__LISTEN` 改（模拟器的 `-addr` 跟着改）。

### 1. 终端一：建产品和设备，启动服务

```sh
export AIIOT_DATA_DIR=./data/plant
export AIIOT_DTU__TLS__LISTEN=:9500
export AIIOT_DTU__TLS__CERT_FILE="$AIIOT_DATA_DIR/dtu-cert.pem"
export AIIOT_DTU__TLS__KEY_FILE="$AIIOT_DATA_DIR/dtu-key.pem"
bin/aiiotd tenant create --name 工厂 --slug plant
```

试用的自签名证书（只对 `127.0.0.1` 和 `localhost` 有效；正式部署换成设备能校验的证书）：

```sh
openssl req -x509 -newkey rsa:2048 -nodes -days 30 \
  -subj /CN=localhost -addext "subjectAltName=IP:127.0.0.1,DNS:localhost" \
  -keyout "$AIIOT_DTU__TLS__KEY_FILE" -out "$AIIOT_DTU__TLS__CERT_FILE"
```

电表的物模型（它有哪些属性）和点表（每个属性在哪个寄存器）：

```sh
cat > "$AIIOT_DATA_DIR/meter-model.json" <<'EOF'
{"properties":[
  {"id":"voltage","name":"电压","type":"float","unit":"V","access":"r"},
  {"id":"current","name":"电流","type":"float","unit":"A","access":"r"},
  {"id":"energy","name":"电量","type":"int","unit":"Wh","access":"r"},
  {"id":"power","name":"功率","type":"float","unit":"W","access":"r"},
  {"id":"temperature","name":"温度","type":"float","unit":"℃","access":"r"},
  {"id":"setpoint","name":"设定值","type":"float","min":0,"max":100,"access":"rw"},
  {"id":"relay","name":"继电器","type":"bool","access":"rw"}
]}
EOF
cat > "$AIIOT_DATA_DIR/meter-points.json" <<'EOF'
{"points":[
  {"id":"voltage","function":3,"address":0,"type":"uint16","scale":0.1},
  {"id":"current","function":3,"address":1,"type":"uint16","scale":0.01},
  {"id":"energy","function":3,"address":2,"type":"uint32"},
  {"id":"power","function":3,"address":4,"type":"float32"},
  {"id":"temperature","function":4,"address":0,"type":"int16","scale":0.1},
  {"id":"setpoint","function":3,"address":10,"type":"uint16","scale":0.1,"access":"rw","min":0,"max":100},
  {"id":"relay","function":1,"address":0,"type":"bool","access":"rw"}
],
"poll_groups":[
  {"name":"fast","interval":"2s","points":["voltage","current","power","relay"]},
  {"name":"slow","interval":"30s","points":["energy","temperature","setpoint"]}
]}
EOF
```

产品、设备、告警规则（电压高于 245 V 告警，回落到 240 V 以下解除），然后启动服务：

```sh
bin/aiiotd product create --name 网关 --key gw --category industrial_gateway
bin/aiiotd product create --name 电表 --key meter --category modbus_meter --model-file "$AIIOT_DATA_DIR/meter-model.json"
bin/aiiotd product set meter --protocol-config-file "$AIIOT_DATA_DIR/meter-points.json"
bin/aiiotd device add --product gw --key SN-GW-1
bin/aiiotd device add --product meter --key M1 --parent SN-GW-1 --address 1
bin/aiiotd device add --product meter --key M2 --parent SN-GW-1 --address 2
bin/aiiotd alarm-rule create --product meter --property voltage --op '>' --threshold 245 --clear 240 --severity critical
bin/aiiotd serve
```

DTU 的设备号（`--key SN-GW-1`）就是它的序列号。

### 2. 终端二：模拟 DTU 和两块电表

模拟电表的电压在 220–240 V 之间变化。`-hold 1:0=2500` 让 1 号表的 0 号寄存器固定为 2500，即 250.0 V，从而触发告警。

```sh
export AIIOT_DATA_DIR=./data/plant
export AIIOT_SIM_HMAC_KEY=$(bin/aiiotd device serial-key --product gw --serial SN-GW-1)
bin/aiiot-sim dtu -addr 127.0.0.1:9500 -tls-ca "$AIIOT_DATA_DIR/dtu-cert.pem" -product gw -serial SN-GW-1 -meters 1,2 -hold 1:0=2500
```

### 3. 终端三：看数据和告警，下发写指令

```sh
export AIIOT_DATA_DIR=./data/plant
bin/aiiotd device list
bin/aiiotd device data M1
bin/aiiotd device data M2 --property voltage --limit 5
bin/aiiotd alarm list --active
bin/aiiotd device write M1 --set setpoint=23.5 --set relay=true
```

依次看到：网关和两块表为 `active`、`online`，末列是 `encrypted`；M1 的最新值里 `voltage` 是 250；M2 最近的电压样本；M1 的一条 `critical` 告警。

写指令先入库，网关在线时最迟一个 `gateway.command_check_interval`（默认 15 秒）后下发。稍等再看，`setpoint` 变为 23.5，`relay` 变为 `true`：

```sh
bin/aiiotd device data M1
```

如果改用明文监听（`dtu.listen`，模拟器不带 `-tls-ca`），上面的 `device write` 会以 `link_not_encrypted` 被拒绝。只有链路另由专网或 VPN 保护时，才应当用 `bin/aiiotd product set gw --allow-plaintext-control` 放开：放开之后，链路上的任何人都能伪造或篡改写指令。

确认告警（`<告警 id>` 换成 `alarm list` 输出的第一列）：

```sh
bin/aiiotd alarm ack <告警 id> --by 值班员
```

让电压恢复：在终端二按 Ctrl-C，不带 `-hold` 重新启动模拟器：

```sh
bin/aiiot-sim dtu -addr 127.0.0.1:9500 -tls-ca "$AIIOT_DATA_DIR/dtu-cert.pem" -product gw -serial SN-GW-1 -meters 1,2
```

几秒后回到终端三，告警状态变为 `cleared`：

```sh
bin/aiiotd alarm list
```

只想保留一段时间的历史数据时，给服务设 `AIIOT_TSDB__RETENTION`（如 `2160h`）。

## 9. 后台账号与管理接口

第一个后台账号用命令建。密码只从环境变量（`--password-env 变量名`）或标准输入（`--password-stdin`）读取，10–128 位：

```sh
read -rs ADMIN_PASSWORD && export ADMIN_PASSWORD
bin/aiiotd account create --username <用户名> --role platform_admin --password-env ADMIN_PASSWORD
# 租户账号另给 --tenant <短名>（只有一个租户时可省）和 --role tenant_admin|operator|viewer
```

服务启动后（`api` 角色，默认开启）登录并调用接口：

```sh
curl -s http://127.0.0.1:8080/api/admin/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"<用户名>","password":"<密码>"}'
# 应答里有 access_token（15 分钟有效）和 refresh_token
curl -s http://127.0.0.1:8080/api/admin/v1/context \
  -H 'Authorization: Bearer <access_token>' \
  -H 'X-Tenant-Id: <租户 id>'        # 只有平台管理员带这个头
curl -s http://127.0.0.1:8080/api/admin/v1/auth/logout \
  -H 'Content-Type: application/json' \
  -d '{"refresh_token":"<refresh_token>"}'
```

App 接口在 `/api/app/v1`，每个请求带 `X-App-Key: <品牌的 app_key>`。

短信验证码需要配置发送通道（`sms.driver`）。正式版目前没有内置的通道，未配置时品牌接口不提供短信登录。联调时用演示版并设 `AIIOT_SMS__DRIVER=fake`，验证码写在数据目录的 `dev-outbox.jsonl` 里。服务放在反向代理后面时，把代理地址填进 `api.trusted_proxies`。

## 演示版：不用任何厂商账号

演示版内置假厂商：识别听到任何声音都返回固定的一句话，大模型返回固定回复，合成的是提示音。用来验证设备接入和整条链路，**不要部署到生产环境**。请用单独的数据目录，以免假配置混进正式数据。

```sh
make build-demo sim
export AIIOT_DATA_DIR=./data/demo
bin/aiiotd-demo setup          # 同时建好假的三份凭据
bin/aiiotd-demo serve
```

另一个终端（同样先设 `AIIOT_DATA_DIR`）：

```sh
bin/aiiot-sim --ota-url '<签到地址>' --out reply.wav --expect stt,llm,tts,audio
bin/aiiotd-demo device confirm <激活码>
```

端到端测试 `make e2e` 用的就是演示版。

## 真实厂商试跑

拿到厂商凭据后，一条命令跑通整条链路，并逐项说明哪里行、哪里不行。脚本会自己构建、建一套临时数据、启动服务、用模拟器扮演玩具，结束后停掉启动的进程。前提同第 1 节，另需 `curl`。

### 凭据文件

默认 `~/.config/aiiot/real.env`，也可以作为第一个参数给出，或用环境变量 `AIIOT_REAL_ENV` 指定。每行 `名称=值`，`#` 开头是注释，**不要加引号**（引号会算作值的一部分）。脚本只解析、不执行文件内容。权限必须是 600，否则拒绝运行：

```sh
mkdir -p ~/.config/aiiot && touch ~/.config/aiiot/real.env && chmod 600 ~/.config/aiiot/real.env
```

| 名称 | 说明 |
| --- | --- |
| `AIIOT_REAL_DOUBAO_API_KEY` | 语音新版控制台：只需这一个密钥 |
| `AIIOT_REAL_DOUBAO_APP_ID`、`AIIOT_REAL_DOUBAO_ACCESS_TOKEN` | 语音旧版控制台：两个一起给。给了 `API_KEY` 时对话用 `API_KEY` |
| `AIIOT_REAL_DOUBAO_ASR_RESOURCE_ID`、`AIIOT_REAL_DOUBAO_TTS_RESOURCE_ID`、`AIIOT_REAL_DOUBAO_VOICE` | 可选 |
| `AIIOT_REAL_LLM_BASE_URL` | OpenAI 兼容接口的根地址 |
| `AIIOT_REAL_LLM_MODEL` | 模型或接入点 ID |
| `AIIOT_REAL_LLM_API_KEY` | 大模型密钥 |
| `AIIOT_REAL_LLM_EXTRA_BODY` | 可选。一行内的 JSON 对象，写进模型凭据的 `extra_body`，即随请求发给厂商的额外字段。不按密钥处理，不要在里面放密钥 |

默认会先“思考”再回答的模型，可能超过 `voice.thinking_timeout`（默认 20 秒），或者推理用完了回答的 token 上限（模型凭据设置里的 `max_tokens`，默认 1024），玩具只会道歉。可以用 `AIIOT_REAL_LLM_EXTRA_BODY` 关掉思考。字段名和取值由厂商决定，以厂商文档为准；下面这种写法与仓库里适配器测试用的一致，火山方舟等是否接受请对照其文档：

```
AIIOT_REAL_LLM_EXTRA_BODY={"thinking":{"type":"disabled"}}
```

大模型的联网测试不带这个字段，它只影响对话链路。

### 运行

```sh
make real-trial                                   # 用默认凭据文件
tool/real-trial.sh /path/to/real.env              # 指定凭据文件
tool/real-trial.sh --wav question.wav             # 用自己的录音（16 位 PCM WAV）
make real-trial ARGS=--fake                       # 演示版假厂商，只检查脚本本身
tool/real-trial.sh --keep-running                 # 结束后服务继续运行，供真机联调
```

macOS 上默认用 `say` 生成一句中文（没有中文系统语音时用英文）；其他系统要用 `--wav` 给录音，并用 `--lang` 说明语言（默认 `zh-CN`）。聆听模式默认 `auto`（由识别服务判断说完），可用 `--mode manual` 对比。

依次执行：适配器的联网测试；构建并初始化；生成语音；启动服务；玩具激活和连接；一轮对话（识别文字、回答文字、回答音频和各阶段耗时）；一轮在播放 1 秒后打断的对话；最后给出识别、大模型、合成三家各自的结论。每一项是 `passed`、`FAILED`（附厂商的报错和排查方向）或 `skipped`（附原因）。有失败时退出码非 0；参数或凭据文件有问题时退出码为 2。

识别和合成的联网测试接受新版控制台的 `API_KEY`，或旧版的 `APP_ID` 与 `ACCESS_TOKEN`（两者都给时用 `API_KEY`）。大模型的联网测试要求模型支持工具调用。

启动服务前，脚本按服务端的规则检查厂商域名解析出的地址和端口（沿用环境里的 `AIIOT_VOICE__BLOCKED_VENDOR_NETWORKS` 与 `AIIOT_VOICE__EXTRA_VENDOR_PORTS`）；端口或网段被拒直接失败。如果不是公网地址（开发机上开着 fake-IP 模式的代理时常见），脚本会提示，并让本次试用的服务允许私有地址（见 4.3），结尾的汇总里会再次说明：这种情况下通过，不代表地址检查和厂商能一起工作。加 `--strict-egress` 则改为直接失败。

### 产物与安全

运行结束会打印运行目录（在系统临时目录下），里面有服务日志、模拟器事件和回答音频 `turn1-reply.wav`，可以播放试听。日志里的密钥在落盘前替换为 `***`；含加密凭据和主密钥的数据目录在结束时删除。

用了 `--keep-running` 时数据目录保留，脚本会打印停止命令、删除命令、真机要填的 OTA 地址和确认激活码的命令。此时设备端口监听所有网卡（地址可用 `--device-host` 指定），试完请及时停掉。
