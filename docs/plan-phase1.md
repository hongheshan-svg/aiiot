# AIIoT 平台实施计划（首期：兼容小智协议的 AI 玩具接入）

## Context

要从零建设一个通用 AI IoT 平台，用来管理各类联网硬件：同一套代码既能单机运行也能组集群，新增硬件品类的成本要低；首期用 AI 玩具把“设备接入 → 语音对话 → 管理 → App”全链路打通。按全新工程建设。

已确认的决定：

| 项 | 决定 |
|---|---|
| 后端 | Go（本机 1.27.5） |
| 设备协议 | 兼容开源固件 xiaozhi-esp32 |
| 连接方式 | WebSocket 与 WebRTC 两种都支持；WebRTC 用标准协议、平台自建，不依赖厂商 RTC 云。小智的 MQTT+UDP 保留，排在两者之后 |
| 单机形态 | 单二进制、零外部依赖 |
| 集群规模 | 按百万级在线设计，首期 3 节点验证 |
| 首期范围 | Web 管理后台、OTA 固件管理、Flutter App（iOS/Android）、多租户与 OEM |
| ASR / TTS | 首批对接火山引擎豆包，架构可插拔 |
| 国际化 | 多语言、多地区从首期起按架构支持：界面与服务端文案、语音识别与合成、角色与音色都按语言区分；首期交付中文和英文。首批海外市场是北美、欧洲、东南亚，每个地区一套独立部署 |

## 借鉴的开源项目

2026-12-25 从 GitHub 核对过。只从 MIT / Apache-2.0 项目里借代码并在 `NOTICE` 注明；其余只借设计。

| 项目 | 许可 | 借什么 |
|---|---|---|
| `78/xiaozhi-esp32`（固件） | MIT | 协议的唯一依据：`docs/ota_zh.md`、`websocket_zh.md`、`mqtt-udp_zh.md`、`mcp-protocol_zh.md`。锁定提交 `275a707` 对照实现 |
| `hackers365/xiaozhi-esp32-server-golang` | MIT | WebSocket / MQTT+UDP 统一的 Transport 抽象、会话状态机、豆包 ASR/TTS 接法、音频下发节奏 |
| `xinnan-tech/xiaozhi-esp32-server` | MIT | 功能全集参照：智控台、角色与音色、OTA、插件 |
| `joey-zhou/xiaozhi-esp32-server-java` | MIT | 设备、角色、音色、对话记录的数据模型 |
| `jetlinks/jetlinks-community` | Apache-2.0 | 通用框架的概念模型：协议包可插拔、统一物模型、网络组件与设备网关分层 |
| `absmach/magistrala` | Apache-2.0 | Go 多协议接入 + NATS 总线 + 多租户的工程组织 |
| `ThingsPanel/thingspanel-backend-community` | Apache-2.0 | Go 平台的插件化协议接入 |
| `thingsboard/thingsboard` | GitHub 显示非标准 | 只借设计：传输层与核心分离、设备 Profile、集群分区 |
| `mochi-mqtt/server` | MIT | 作为内嵌 MQTT Broker 直接依赖 |
| `pion/webrtc` | MIT | 作为网关内置的 WebRTC 服务端直接依赖（纯 Go） |

## 架构

### 1. 一个二进制，三种角色

`aiiotd --roles=all|gateway|api|worker`。单机用 `all`；集群按角色分开部署、各自横向扩展。

- **gateway**：设备接入（OTA HTTP、WebSocket、WebRTC、MQTT、UDP）和语音会话。音频不过消息总线，会话就跑在持有连接的节点上。
- **api**：管理后台与 App 的 REST 接口，并托管内嵌的后台静态资源。
- **worker**：异步任务，包括对话落库、OTA 批量任务、用量统计、定时调度。

### 2. 可插拔基础设施

业务代码只依赖 `internal/infra` 里的接口，由配置选驱动。

| 能力 | 单机 | 集群 |
|---|---|---|
| 关系存储 | SQLite（`modernc.org/sqlite`，纯 Go） | PostgreSQL |
| 消息总线 | 内嵌 NATS（进程内连接，JetStream 落本地文件） | 外部 NATS 集群 |
| 键值 / 在线状态 / 锁 | 内存实现 | Redis |
| 对象存储（固件、音频） | 本地目录 | S3 兼容（MinIO / OSS） |
| 设备 MQTT | 内嵌 mochi-mqtt | 每个 gateway 节点内嵌 mochi-mqtt，前置四层负载均衡 |

三点说明：

- **总线只有一套代码**：单机把 NATS 嵌进进程，集群连外部 NATS，主题、队列组、请求应答语义完全一致，避免“单机能跑、集群出错”。
- **两种数据库用 ent 解决**：表结构只在 Go 里定义一次，Atlas 为两种方言各生成版本化迁移并内嵌，启动时自动执行。禁用方言特有类型。
- **集群不引入 EMQX**：设备只和平台通信，不需要通用发布订阅集群；网关节点自己终结 MQTT，下行靠 NATS 按设备主题路由，单机与集群路径相同。EMQX 留作二期的可选外接适配。

### 3. 通用硬件框架（四层）

这是“以后容易加硬件”的核心，接口放在 `internal/gateway/protocol/adapter.go` 与 `internal/capability/capability.go`。

```go
// 协议适配器：把某种设备协议翻译成平台统一消息
type Adapter interface {
    Name() string                    // "xiaozhi"、"mqtt-thing"
    Transports() []transport.Kind    // ws / mqtt / udp / http
    HTTPRoutes(r chi.Router)         // 设备侧 HTTP，如 OTA、激活
    Accept(ctx context.Context, c transport.Conn) (Session, error) // 握手 + 鉴权
}
type Session interface {
    Device() core.DeviceRef
    Recv() <-chan core.Message       // 上行
    Send(ctx context.Context, m core.Message) error // 下行
    Close(reason string) error
}
// 能力插件：挂在会话上的业务能力
type Capability interface {
    Name() string                    // "voice"、"ota"、"mcp"、"telemetry"
    Attach(ctx context.Context, s protocol.Session, p core.Product) (Handler, error)
}
```

1. **传输层** `gateway/transport`：WebSocket、WebRTC、MQTT、UDP、HTTP，只管连接和收发字节。每种传输向上暴露同一组东西：一条控制消息通道、一条音频帧通道，以及本连接的音频参数（采样率、帧长），上层不关心底下是哪一种。
2. **协议适配器** `gateway/protocol/<name>`：注册表式插件，产出统一消息——属性上报、事件、服务调用与应答、媒体流开/帧/关、上下线、OTA 状态。
3. **统一设备模型** `core`：租户 → 产品 → 设备；产品带物模型（属性 / 事件 / 服务）；设备影子保存上报值与期望值。
4. **能力插件** `capability`：语音对话、OTA、设备端 MCP 工具、遥测。**产品品类 = 协议适配器 + 一组能力 + 默认物模型**。

新增硬件的三档成本：

- 已有协议的新产品：后台建产品、配物模型，不写代码。
- 新协议：实现一个 `Adapter` 包并在 `cmd/aiiotd/plugins.go` 注册。
- 新能力（如摄像头、录音笔转写）：实现一个 `Capability`。

首期同时实现第二个适配器 `mqtt-thing`（标准主题的 JSON 物模型协议，最小版），用来证明框架确实通用，而不是只为小智写的。

### 4. 小智协议适配（`gateway/protocol/xiaozhi`）

- **OTA 与激活**：`POST /xiaozhi/ota/` 返回 `websocket{url,token}` 或 `mqtt{endpoint,client_id,username,password,publish_topic}`、`server_time`、`firmware`、未绑定时的 `activation{code,message,challenge}`；`POST /xiaozhi/ota/activate` 返回 202（等待）或 200（已绑定）。请求头 `Device-Id`（MAC）、`Client-Id`（UUID）、`User-Agent`（板型/版本）、`Activation-Version`、`Serial-Number`。支持 v1（查询绑定）与 v2（序列号 + HMAC-SHA256）。
- **多租户归属**：设备首次出现时按 OTA 路径里的产品标识归属，`/d/{productKey}/xiaozhi/ota/`（固件的 OTA 地址可配）；不带标识的落到按域名解析出的租户默认产品。
- **WebSocket**：握手头 `Authorization: Bearer`、`Protocol-Version`、`Device-Id`、`Client-Id`；`hello` 互换；文本帧 `listen / abort / mcp / stt / llm / tts / system / custom`；二进制帧为 Opus（16 kHz 单声道 60 ms），支持二进制封装版本 1、2、3。
- **WebRTC**（标准协议，网关内置服务端，用纯 Go 的 `pion/webrtc`，单二进制不变）：
  - 信令：一次 HTTP 往返。客户端 `POST` SDP offer（`Authorization: Bearer`），网关回 SDP answer 和会话地址，`DELETE` 该地址结束会话。网关有公网地址，候选在 answer 里一次给全，不做逐条协商。
  - 设备从哪知道信令地址：OTA 应答里加一个 `webrtc{url,token}` 对象，与 `websocket`、`mqtt` 并列。原版固件只读它认识的键（已对照 `main/ota.cc` 核实），多出的键不影响。
  - 音频：一条双向 Opus 音轨，自带 DTLS-SRTP 加密。帧长按 WebRTC 惯例是 20 ms，而 WebSocket 是 60 ms，所以语音管线的编码帧长取自传输层给的音频参数，不写死。上行加小抖动缓冲，丢包用 Opus 自带的补偿。
  - 控制：一条可靠有序的数据通道，承载和 WebSocket 文本帧完全相同的 JSON 消息（`hello / listen / abort / mcp / stt / llm / tts …`）。适配器因此分两层：各传输各自的封装，和共用的消息语义与会话状态机。
  - 网络：每个网关节点只开一个 UDP 端口承载全部 WebRTC 会话，对外通告 `node.advertise_host`；UDP 被封的网络可选开一个 TCP 端口兜底。服务端有公网地址，首期不需要 TURN。
  - 客户端：带 WebRTC 的设备固件、浏览器（后台“在线调试”里直接和角色对话）、模拟器。小智原版固件没有 WebRTC（已核实），设备端见“风险”。
- **MQTT + UDP**：控制走 MQTT，`hello` 应答里下发本节点的 UDP 地址、AES 密钥和随机数；音频为 AES-CTR 加密的 Opus，16 字节包头（类型、长度、ssrc、时间戳、序号）。
- **设备端 MCP**：平台作为 MCP 客户端，经 `type:"mcp"` 消息做 `initialize / tools/list / tools/call`。设备上报的工具自动映射为物模型的“服务”，同一份定义既给大模型做工具调用，也给后台和 App 做远程控制。
- **凭据**：WebSocket token 和 MQTT 用户名密码都是平台签发的短期签名令牌，握手与 Broker 鉴权钩子各自校验。

### 5. 语音管线（`capability/voice`）

状态机：空闲 → 聆听 → 思考 → 播报，`abort` 随时打断并取消下游。

流程：Opus 解码 → 流式 ASR → 大模型流式输出 → 按句切分 → 流式 TTS → 重采样并编码为 60 ms Opus → 按实时节奏下发，同时发 `stt`、`llm`（表情）、`tts start / sentence_start / stop`。

接口与首期实现：

| 接口 | 首期实现 | 说明 |
|---|---|---|
| `ASR` | 豆包流式识别 | 断句用厂商自带端点检测 |
| `TTS` | 豆包流式合成 | 输出 PCM，由平台统一编码 Opus |
| `VAD` | 能量阈值（纯 Go）兜底 | Silero 等留作二期插件 |
| `LLM` | Anthropic 适配器 + OpenAI 兼容适配器 | 见下 |
| `Moderation` | 关键词表 | 儿童内容安全的挂点，厂商审核二期 |
| `Memory` | 最近 N 轮 + 摘要 | 存数据库 |

大模型两个适配器，按“角色”选择：

- **Anthropic**：官方 Go SDK `github.com/anthropics/anthropic-sdk-go/v2`，`client.Messages.NewStreaming` 流式 + 手写工具循环（需要边出字边送 TTS、可被打断）。默认模型 `claude-opus-5-6`，`output_config.effort` 设为 `low` 以压低首字延迟；默认开启服务端拒答回退并处理 `stop_reason: "refusal"`。该模型要求 30 天数据保留，且部署地需能访问其 API。
- **OpenAI 兼容**：覆盖豆包方舟、通义、DeepSeek 等国内模型，与豆包 ASR/TTS 同账号即可联调。

各租户的厂商密钥用主密钥做 AES-GCM 加密后入库；ASR 秒数、TTS 字数、模型 token 按租户计量。

### 6. 多租户与 OEM（`iam`）

- 所有业务表带 `tenant_id`，由 ent 的 mixin + 拦截器强制过滤，业务代码无法绕过。
- 层级：平台超管 → 租户（OEM 厂商）→ 产品 → 设备；App 用户属于租户。
- 后台账号用内置角色 + 权限码（平台管理员、租户管理员、运营、只读）。
- OEM 配置按租户：品牌名、Logo、主题色、激活提示文案、自定义域名（按 Host 解析租户）、App 包配置、模型与额度。

### 7. 集群运行方式

- **下行路由**：设备连上哪个 gateway，该节点就订阅 NATS 主题 `dev.<tenant>.<device>.down`。任何节点要下发消息或调用设备工具，向该主题发布（请求应答）即可，不维护路由表。
- **音频粘性**：WebSocket 音频本来就在同一连接上；UDP 地址由处理 `hello` 的节点下发自己的公网地址，天然粘到本节点。WebRTC 同理：信令请求落到哪个节点，那个节点就在 answer 里给出自己的公网 UDP 地址，媒体直连它。
- **节点故障**：设备重连到其他节点，会话上下文从数据库和 Redis 恢复。
- **入口**：四层负载均衡转发 TCP（HTTP/WS、WebRTC 信令、MQTT）；UDP（WebRTC 媒体、小智 UDP 音频）直达各节点公网地址，所以每个 gateway 节点要有可达的公网 UDP 端口。

### 8. 国际化

原则：语言、地区、时区都是数据，不写死在代码里。首期交付中文和英文，再加一种语言不改架构。

- **语言标识**：统一用 BCP 47（`zh-CN`、`en-US`、`ja-JP`）。匹配时逐级回退：`en-GB` → `en` → 品牌的默认语言。
- **四种语言各管各的**：

  | 谁的语言 | 从哪来 | 用在哪 |
  |---|---|---|
  | 设备 | 固件在 OTA 请求里带 `Accept-Language`（已对照 `main/ota.cc` 核实），存到设备上 | 激活提示的语言、默认角色的选择 |
  | 角色 | 角色自己的 `language` | 对话的语言：语音识别的语种、大模型回答的语种、可选音色的范围 |
  | App 用户 | App 请求的 `Accept-Language`，并存到用户上 | App 界面、服务端返回的提示、短信与邮件模板 |
  | 后台账号 | 后台里的语言设置 | 后台界面 |

- **语音链路**：语音识别和语音合成的接口都带语种参数。厂商配置按“种类 + 语言”选默认，中文走豆包，其他语言可以配别的厂商，没有对应语言的配置时回落到租户默认。按句切分同时处理中日韩和西文标点。内容安全词表按语言分。
- **文案**：
  - App：每个功能自带文案类，缺翻译编译不过，加语言就是加一个子类。日期和数字按地区格式化。布局用“起、止”方向而不是“左、右”，为以后从右到左书写的语言留余地（首期不交付）。
  - 后端：错误的 `code` 稳定不变，`detail` 按 `Accept-Language` 从文案目录里取；短信、邮件模板按语言。
  - 管理后台：从第一个页面起就走多语言框架，中英文。
  - 品牌配置里展示给用户的内容（品牌名、激活提示、协议与隐私链接）按语言各存一份，另有默认语言和支持的语言列表。
- **账号**：手机号一律 E.164。品牌配置给出允许的国家区号和登录方式（国内默认手机验证码，海外默认邮箱）。短信、邮件发送都是可插拔接口，按地区配置厂商。
- **时间**：存储和接口一律 UTC。租户有时区（IANA 名，如 `Asia/Shanghai`），按天统计的用量以租户时区的自然日为准。App 和后台按使用者本机的时区显示。
- **地区部署**：一个地区一套独立部署，各有自己的数据库、对象存储和域名，数据不出地区，地区之间不同步。设备固件里的 OTA 地址决定设备属于哪个地区。App 内置品牌的地区列表（名称和接口地址），注册时按所选国家或地区确定，账号只存在于该地区。配置里加 `node.region` 标签，用于指标和日志。首批地区：中国大陆、北美、欧洲、东南亚。跨地区的统一账号和全局目录留到二期。
- **厂商**：大模型的两个适配器已覆盖海内外（Anthropic、OpenAI 兼容）。语音首批只有豆包，面向中国大陆；海外要再接一家语音厂商，接口不变。要求：英语的流式识别与流式合成，在北美、欧洲、东南亚有就近的接入点，欧洲的数据能留在欧洲。选型见“风险”。
- **合规**：各地区的隐私法规不同（北美的 COPPA、欧洲的 GDPR、东南亚各国的个人数据保护法）。平台提供能力，条款由法务按地区确定：注销账号；按用户导出和删除数据；录音与对话的保留期限按品牌配置；数据留在本地区；家长同意流程做成按品牌可开关的功能，默认关闭。

## 目录结构

```
aiiot/
├── cmd/aiiotd/            主程序（main.go、plugins.go 注册适配器与能力）
├── cmd/aiiot-sim/         小智协议设备模拟器：联调、端到端测试、压测
├── internal/
│   ├── core/              领域模型：tenant、product、device、thingmodel、shadow、message
│   ├── infra/             store(ent) / bus(nats) / kv / blob / config / crypto / log / metrics
│   ├── gateway/           transport/ · protocol/{xiaozhi,mqttthing}/ · session/
│   ├── capability/        voice/{asr,llm,tts,vad,memory,moderation}/ · ota/ · mcp/ · telemetry/
│   ├── audio/             Opus 编解码、重采样
│   ├── iam/               认证、权限、多租户、OEM
│   ├── api/               admin/ · app/（huma + chi，自动生成 OpenAPI）
│   └── worker/            异步任务与调度
├── web/admin/             Vue 3 + TypeScript + Vite + Element Plus（pnpm），产物内嵌进二进制
├── app/                   Flutter App（Riverpod、go_router、由 OpenAPI 生成的 dio 客户端）
├── deploy/                standalone 配置、cluster 的 compose 与负载均衡配置
├── api/openapi/           导出的 OpenAPI 与客户端生成脚本
├── docs/                  架构、适配器开发指南、小智协议对照表
└── test/e2e/              基于模拟器的端到端用例
```

## 里程碑

后端按 M0 → M5 顺序推进。App（M4）自 M0 起并行开工：按 `docs/domain-model.md` 的接口约定和 `api/openapi/app-v1.yaml` 契约开发，先接内置的假后端，待 M2 的后端接口就绪后切换联调。每个里程碑可独立验收。

**M0 骨架与基础设施**
- `git init`、`go.mod`、`Makefile`（`make check` = 格式、vet、静态检查、测试、前端构建）。
- 配置、角色开关、`infra` 四类接口与全部驱动、ent 表结构与迁移、健康检查与指标。
- 先做一次验证性构建：静态链接 libopus，产出 linux/amd64、linux/arm64、darwin/arm64 的单文件。

**M1 设备打通（WebSocket 与 WebRTC）**
- `xiaozhi` 适配器的 OTA、激活、消息语义与会话状态机；`audio` 包；`voice` 管线；豆包 ASR/TTS；两个大模型适配器；打断。
- 两种传输接到同一个适配器和同一条语音管线：先 WebSocket，再 WebRTC（信令、Opus 音轨、数据通道、单 UDP 端口）。
- `aiiot-sim --transport=ws|webrtc`：走完 OTA → 激活 → hello → 上传音频 → 收 TTS。另带一个浏览器测试页，用麦克风经 WebRTC 直接对话。
- 最小引导：命令行创建租户、产品、角色，命令行确认激活码。
- 语言从设备贯通到语音链路：设备上报的语言入库；角色的语言传给语音识别、大模型和语音合成。
- 验收：原版固件真机经 WebSocket 能对话、能打断；模拟器和浏览器经 WebRTC 走同一流程。WebRTC 真机验收取决于带 WebRTC 的固件，见“风险”。

**M2 平台核心与管理后台**
- 多租户与权限；产品、物模型、设备、影子；角色（人设、模型、音色）；厂商密钥配置与连通性测试；对话记录；用量统计。
- 设备端 MCP 客户端与“工具 ↔ 物模型服务”映射。
- 国际化的平台部分：租户时区与默认语言、品牌配置按语言保存、后端文案目录（中英）、厂商配置按语言选默认。
- 隐私能力：录音与对话的保留期限按品牌配置并到期清理、按用户导出与删除数据。
- 后台页面：登录、租户、产品、设备（含在线调试：实时事件流、下发工具调用）、角色、厂商配置、对话记录、用户、品牌配置。界面中英双语。

**M3 MQTT+UDP、常在线与 OTA 管理**
- 内嵌 Broker 与鉴权钩子、UDP 音频通道；在线状态与平台主动下发。
- 固件库（上传、按板型与版本匹配）、升级任务（灰度比例、批量、进度与失败统计）。
- `mqtt-thing` 通用适配器最小版及其模拟设备。

**M4 Flutter App 与 OEM（与后端并行）**
- 账号（手机验证码走可插拔短信接口，开发态固定验证码；另支持邮箱密码）。
- 输入或扫码激活码绑定设备、设备列表与详情（在线状态、音量等属性控制）、角色选择与编辑、对话记录。
- 配网先用固件自带的热点配网，App 内给引导；蓝牙 BluFi 配网列为本里程碑的可选项。
- 品牌配置下发：启动时按租户拉取主题与文案，构建 flavor 区分包名。
- 国际化：界面中英双语并可扩展、手机号区号选择、按品牌的地区列表选择接口地址。

**M5 集群验证与可观测性**
- `deploy/cluster`：3 个 `aiiotd` + PostgreSQL + NATS + Redis + MinIO + 负载均衡。
- 用模拟器并发压测；演练杀节点后的重连与会话恢复；指标与结构化日志。
- 按地区独立部署的配置样例（地区标签、各自的域名与存储）。

二期（不在本计划内）：脚本化编解码实现零代码接入、规则引擎与场景联动、声纹与声音复刻、知识库、计费、小程序、EMQX 外接。

## 验证

- **单元与集成**：`go test ./...`；存储层用例对 SQLite 和 PostgreSQL 各跑一遍（PostgreSQL 用本机 Docker）。
- **端到端，无需密钥**：`test/e2e` 启动单机实例，配假的 ASR/LLM/TTS，由 `aiiot-sim` 走完整流程并断言消息顺序与音频帧格式。
- **真实厂商冒烟**：配置豆包与大模型密钥后，`aiiot-sim --wav sample.wav`，检查识别文本、回复文本与回放音频，记录各环节延迟。
- **真机**：ESP32-S3 开发板刷 xiaozhi 固件，OTA 地址指向本机服务；在后台或 App 输入激活码；做唤醒、对话、打断、音量工具调用、固件升级。
- **WebRTC**：模拟器走完整流程并断言与 WebSocket 路径相同的消息顺序；浏览器测试页用麦克风实际对话并打断；丢包和乱序用模拟器注入后仍能识别。
- **MQTT+UDP**：模拟器与真机各验证一次；断网重连后音频通道能重新协商。
- **通用性**：`mqtt-thing` 模拟设备上报属性、接收服务调用，后台可见。
- **集群**：compose 起 3 节点，模拟器并发在线；对话中杀掉一个 gateway，设备重连后继续；从 api 节点向连在另一节点的设备调用工具成功。
- **后台与 App**：后台用 Playwright 走登录 → 建产品 → 绑设备 → 看对话；App 跑 `flutter test`，并在模拟器上手动走绑定与角色切换。
- **CI**：全部验证在本地完成，首期不建 GitHub Actions；以后要加时限定路径触发、取消旧运行并缓存依赖。提交只在你同意时做，不推送远端。

## 风险与待核对

- **Opus 需要 CGO**：成熟的 Opus 编码器只有 libopus，所以构建时要 C 工具链并静态链接；运行时仍是单文件零依赖。M0 先验证交叉编译。
- **固件不主动订阅下行主题（已对照源码核实）**：`docs/reference/xiaozhi-esp32/main/protocols/mqtt_protocol.cc` 里没有任何 subscribe 调用；设备只向 `publish_topic` 发布，收到的任何 PUBLISH 都按 JSON 的 `type` 处理、不看主题。所以 Broker 必须在设备连上时代为订阅，或直接向该连接下发（mochi 的钩子可以做）。
- **UDP 包头就是 AES-CTR 的 IV（已核实）**：服务端下发 16 字节 nonce，设备每包改写其中第 2–3 字节为负载长度、8–11 为时间戳、12–15 为递增序号，其余字节保持服务端的值；这 16 字节同时作为包头放在密文前面。
- **固件实际处理的下行消息类型（已核实）**：`tts`、`stt`、`llm`、`mcp`、`system`、`alert`、`notify`、`custom`；`hello` 与 `goodbye` 在协议层处理。
- **新版设备 MCP**（能力位 `mcp_20260728`）与 UDP 探测扩展：实现时以锁定提交的文档为准，先做基础版。
- **豆包接口细节**（鉴权、帧格式、端点检测参数）：以火山引擎官方文档为准，参考 Go 版开源实现。
- **WebSocket 模式不常在线**：设备只在对话时连接，M3 之前后台看到的“在线”来自最近一次 OTA 签到。
- **WebRTC 的设备端固件不在原版小智里（已核实）**：锁定版本的固件只有 WebSocket 和 MQTT+UDP 两个协议类。平台侧先用模拟器和浏览器验收；真机要给固件加一个 WebRTC 协议实现（可基于乐鑫的 esp-webrtc-solution，其信令方式与许可待核对），由谁做、何时做待定。
- **WebRTC 需要公网 UDP**：每个 gateway 节点要有可达的 UDP 端口；云上要放行安全组，家用或办公网络做演示时可能要端口映射。
- **海外语音厂商选型中**：豆包面向中国大陆。首批海外市场（北美、欧洲、东南亚）要另接一家语音识别与合成厂商；定下来并接好之前，海外部署只有大模型可用，语音不可用。
- **海外的儿童隐私法规**：已决定不做监护人同意（App 本来就是监护人在操作），这是按国内情况定的。北美和欧洲在首批市场里，两地对儿童数据有专门要求（例如美国 COPPA 的可验证家长同意），玩具录下的孩子的声音属于受保护的数据。所以家长同意做成按品牌可开关的功能，默认关闭；北美、欧洲上线前由法务确认是否打开以及采用什么形式。海外大模型和语音厂商的数据保留条款也要写进隐私政策。
- **跨境网络**：设备与服务端跨境连接不稳定，所以按地区就近独立部署，而不是一套全球部署。
- **首期范围大**：六个里程碑，M0–M1 是其余全部的前提，M4 工作量最大。

## 前置准备（需要你提供或安装）

- 火山引擎豆包的 ASR、TTS 凭据；至少一个大模型的密钥。
- 国际化：海外语音厂商的账号（选型后）；北美、欧洲、东南亚各地区的服务器与域名；各地区的隐私政策与服务协议文本。
- 一块能刷 xiaozhi 固件的 ESP32-S3 开发板，以及烧录工具（本机未装 esptool / ESP-IDF）。
- Flutter 本机已装（不在 PATH 里），Android 与浏览器预览可用；iOS 构建还缺 CocoaPods。
- WebRTC 真机验收用的固件或开发板（原版小智固件不带 WebRTC）。
- 本机已具备：Go 1.27.5、Node 26 + pnpm、Docker、libopus 1.6.1。
