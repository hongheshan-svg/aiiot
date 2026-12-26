# 领域模型与接口约定

后端存储层、管理后台和 App 共同遵守的契约。要改实体或接口约定，先改这里，再改代码。

## 通用约定

- **标识**：所有主键是 UUIDv7 字符串。
- **时间**：RFC 3339，UTC，例如 `2026-12-25T06:30:00Z`。按天的统计用租户时区的自然日；显示时由客户端换成本机时区。
- **JSON 字段**：snake_case。可空字段省略或为 `null`，客户端两种都要能处理。
- **路径前缀**：App 用 `/api/app/v1`，管理后台用 `/api/admin/v1`。
- **分页**：`?limit=`（默认 20，最大 100）和 `?cursor=`；响应为 `{"items": [...], "next_cursor": ""}`，空串表示没有下一页。
- **错误**：RFC 9457 的 `application/problem+json`，含 `type`、`title`、`status`、`detail`，另加稳定的 `code`（如 `auth.invalid_code`、`device.activation_code_expired`）。客户端按 `code` 分支和本地化，不解析 `detail`。
- **鉴权**：`Authorization: Bearer <access_token>`。access token 有效 15 分钟；refresh token 有效 30 天，每次刷新轮换（细则见“接口语义”）。
- **品牌识别**：App 的每个请求带 `X-App-Key`，由它确定租户和品牌；登录后令牌里也带租户，两者不一致时拒绝。
- **语言**：一律用 BCP 47 标识（`zh-CN`、`en-US`）。请求带 `Accept-Language`，后端据此返回本地化的提示文案；匹配不到时逐级回退（`en-GB` → `en` → 品牌默认语言）。整体方案见 `docs/plan-phase1.md` 的“国际化”。
- **幂等**：创建类请求可带 `Idempotency-Key`，相同键在 24 小时内返回同一结果。

## 实体

所有业务实体都带 `tenant_id`、`created_at`、`updated_at`，下面不再重复列出。

### Tenant 租户
`id`、`name`、`slug`（唯一）、`status`（`active` / `suspended`）、`timezone`（IANA 时区名，默认 `Asia/Shanghai`，用量按它的自然日统计）、`default_locale`（默认语言，默认 `zh-CN`）。

### Brand 品牌（OEM 配置，一个租户可有多个）
`id`、`app_key`（唯一，App 构建时写入）、`name`、`logo_url`、`primary_color`、`secondary_color`（`#RRGGBB`）、`dark_mode`（`system` / `light` / `dark`）、`activation_message`（设备播报激活码时的提示文案）、`support_url`、`privacy_url`、`terms_url`、`custom_domain`、`features`（字符串数组，开关可选功能，如 `custom_agents`、`blufi`、`voiceprint`、`voice_clone`；新建品牌默认 `["custom_agents"]`，家长默认可自建角色，品牌从中去掉即关闭）、`default_locale`（品牌的默认语言，默认 `zh-CN`）、`supported_locales`（支持的语言列表，默认 `["zh-CN"]`）、`localized`、`phone_country_codes`（允许的国家区号，默认 `["+86"]`）、`login_methods`（可用的登录方式：`sms` 手机验证码、`email` 邮箱，默认两者，不能为空；品牌接口里的 `sms_login`、`email_login` 由它得出，短信另需服务端配置了发送通道，写在 `features` 里的这两项不起作用）、`terms_version`（用户协议版本，默认空串）、`regions`（地区列表，App 据此选择连哪个地区，默认空）。

`localized` 按语言保存展示给用户的内容，键是语言标识；每个值的字段都可省略：`name`、`activation_message`、`terms_url`、`privacy_url`、`support_url`。上面的单值字段是默认语言的值。`regions` 的每一项是 `{"code": "", "name": "", "api_base_url": ""}`。

### AdminUser 后台账号
`id`、`tenant_id`（平台级账号为空）、`username`、`email`、`password_hash`、`role`（`platform_admin` / `tenant_admin` / `operator` / `viewer`）、`status`（`active` / `disabled`）、`locale`（后台界面与提示语言，可空串）、`last_login_at`。

### EndUser App 用户
`id`、`phone`、`email`（两者至少一个，租户内唯一）、`password_hash`、`nickname`、`avatar_url`、`status`（`active` / `disabled` / `deleted`）、`locale`（界面语言，发短信、邮件时用；可空串）、`country`（注册时选的国家或地区，ISO 3166-1 两位大写代码；可空串）、`last_login_at`。

### Product 产品
`id`、`key`（全局唯一，出现在设备的 OTA 地址里）、`name`、`category`（品类名，如 `ai_toy`、`generic`；写法规则同 `protocol`，见下文“品类”）、`protocol`（协议适配器的名字，如 `xiaozhi`、`mqtt-thing`；小写，至多 32 个字符。新增适配器不需要迁移，名字是否已注册由创建产品的代码检查）、`capabilities`（`voice`、`ota`、`mcp`、`telemetry` 的子集）、`thing_model`（见下）、`board_types`（字符串数组，匹配小智固件上报的板型）、`provisioning`（开通方式：`activation_code` 默认，`preregistered` 预登记；见下文“开通方式”）、`protocol_config`（见下文“协议配置”）、`is_default`（租户的默认产品，不带产品标识的签到落到它）、`status`（`active` / `disabled`）、`require_proof`（布尔，默认否：打开后，设备要先证明自己持有按序列号派生的密钥，才能拿到激活码和令牌；打开之前已激活的设备不受影响，之前发出的激活码作废）、`allow_plaintext_control`（布尔，默认否：允许在没有加密的连接上控制本产品的设备，见“链路加密与控制”）、`presentation`（控制台怎样显示物模型里的属性，按属性 id：`list` 进设备列表、`key` 设备页的关键指标、`widget` 为 `number` / `gauge`（int、float）、`switch`（bool）、`state`（bool、enum、string、int）。它不描述硬件，所以与物模型分开存；只能引用物模型里有的属性，改物模型时不再适用的设置自动丢弃。产品的规则在 `internal/product`，运维命令与管理接口共用）、`display`（App 怎样展示这个产品，见 [app-framework.md](app-framework.md)）。

**品类**是新建产品时的一组默认值：协议、能力、开通方式、默认物模型。它登记在代码里的注册表（`internal/category`），只按名字引用协议和能力；新增品类不需要迁移，名字是否已登记由创建产品的代码检查。`generic` 内置且没有任何默认值；`ai_toy`（协议 `xiaozhi`、能力 `voice`、`mcp`、`telemetry`，开通方式 `activation_code`，默认物模型有音量、亮度、电量）在 `internal/category/aitoy`，由主程序的插件清单引入。工业品类 `industrial_gateway` 和 `modbus_meter`（协议 `dtu`、能力 `telemetry`、开通方式 `preregistered`，没有默认物模型）在 `internal/category/industrial`。默认值只在创建时抄进产品，之后两者无关。

**协议配置** `protocol_config` 是协议适配器在物模型之外需要的内容（如点表、从站地址），产品和设备各一份，默认 `{}`。必须是 JSON 对象，至多 256 KiB，只能整体替换；平台不解释它，由适配器解释和校验：适配器实现了 `protocol.ConfigValidator` 时，运维命令在保存前让它检查。配置引用物模型的适配器（如 `dtu` 的点表）另实现 `protocol.ModelValidator`：保存协议配置或物模型时（`product set --protocol-config…`、`--model-file`，两者同时给出时按新的一对），两者必须对得上，否则拒绝。设备连上时，两份配置随会话交给适配器，之后的修改到下次连接才生效。

`thing_model` 的结构：
```json
{
  "properties": [{"id": "volume", "name": "音量", "type": "int", "min": 0, "max": 100, "unit": "%", "access": "rw"}],
  "events":     [{"id": "low_battery", "name": "电量低", "params": []}],
  "services":   [{"id": "self.audio_speaker.set_volume", "name": "设置音量", "source": "mcp",
                  "input_schema": {"type": "object", "properties": {"volume": {"type": "integer"}}}}]
}
```
`type` 取 `bool`、`int`、`float`、`string`、`enum`、`json`；`access` 取 `r`、`rw`。运维手写的模型（`--model-file`）按严格方式解析：不认识的字段（如拼错的 `min`）和类型不对的值会被拒绝，错误指明属性和字段（`core.ParseThingModelStrict`）。读库里已存的模型则忽略不认识的字段，旧节点因此能接受新模型。

属性可带 `read`（`{"service", "path"}`）和 `write`（`{"service", "argument"}`），表示它由设备的服务读出和写入；没有的由协议适配器负责。服务的 `source` 为 `mcp` 表示它是设备自己的 MCP 工具；`hidden`（布尔）对最终用户隐藏，`user_only`（布尔）不提供给语言模型。设备上报的工具不写进产品，见 `DeviceManifest` 和 [device-tools.md](device-tools.md)。

### Device 设备
`id`、`product_id`、`device_key`（小智设备为小写、冒号分隔的 MAC；产品内唯一）、`client_id`、`serial_number`、`name`、`status`（`inactive` 未激活 / `active` / `disabled`）、`online`（只读，由在线状态推导）、`link_encrypted`（只读：当前连接是否加密，只在 `online` 时有意义）、`last_seen_at`、`firmware_version`、`board_type`、`ip`、`activated_at`、`group_id`（所属分组，可空）、`parent_id`（上级网关设备，可空）、`held_since`（本次持有开始的时间，可空）、`parent_since`（来到当前网关的时间，可空）、`carried`（经上次移动仍保有访问的用户各自的起点，可空 JSON）、`address`（在网关上的地址，如 Modbus 从站号；默认空串）、`protocol_config`（见上文“协议配置”）、`language`（固件最近一次签到时上报的语言；可空串）、`credential_epoch`（设备令牌的代号，默认 0；见“存储层规则”）、`metadata`（JSON）。

设备在注册表里的状态（签到和绑定接口据此应答，不入库）：`active` 已激活；`pending` 等待确认激活码；`unproven` 产品要求出示证明而设备还没有通过；`foreign` 设备号已被另一个客户端标识占用，且受保护（见下文“换了客户端标识的设备”）；`disabled` 已停用；`unregistered` 预登记产品上没有登记过的设备号（此时没有设备行）；`registered` 已登记、还没有连接过。产品要求证明而设备未通过时，确认激活码会被拒绝，App 的绑定接口实现时要给它一个专门的错误码。

#### 开通方式

产品的 `provisioning` 决定设备怎样产生。

- `activation_code`（默认）：设备首次签到时创建，得到 6 位激活码，有人确认后变为 `active`。
- `preregistered`：运维事先登记（`Register`）：产品、设备号，可选序列号、名称、分组、上级与地址、协议配置；登记后为 `inactive`。签到**永远不会**创建设备，任何设备都拿不到激活码：没登记的是 `unregistered`，登记了还没连过的是 `registered`，两者的签到都不写任何数据。首次通过认证的连接调用 `Activate`，设备变为 `active`，记下 `activated_at` 和本次出示的客户端标识（协议没有这个概念时为空）。停用的设备不能激活。
- 小智签到对预登记产品的应答：未登记的设备返回 403；已登记的在签到时激活并直接拿到令牌，没有激活码；产品打开了 `require_proof` 时，先走质询流程，证明通过后才激活（登记时填了序列号的，证明必须出自这个序列号）。挂在网关下的设备签到一律 403。
- 只有预登记产品能用 `Register` 和 `Activate`。产品改为预登记后，之前发出的激活码不能再确认。

#### 网关下挂设备

`parent_id` 指向它挂在哪台网关设备上，`address` 是它在网关上的地址。

- 两者同时有或同时没有；地址在同一网关下唯一，至多 128 字节，不含控制字符和首尾空白。
- 只有一层：上级自己不能有上级；已经带下挂设备的设备不能再指定上级；设备不能是自己的上级。
- 上级必须是同一租户的设备。还有下挂设备的网关不能删。
- 注册表（`internal/device`）在 `Register`（带上级）和 `SetParent` 时检查：下挂设备产品的协议与网关产品相同（`ErrProtocolMismatch`）；下挂设备产品的每个能力都声明能服务网关下挂设备（`ErrNotBehindGateway`）；适配器实现了 `protocol.AddressValidator` 时地址格式合法（`dtu` 要求 `1`–`247` 的十进制数），没有实现则任何地址都接受。
- 这些检查需要协议适配器和能力，经 `device.Options.Plugins` 注入；唯一的实现是 `internal/product` 的 `NewPlugins`，服务端角色和运维命令用同一份。没有注入时，`Register` 和挂接（`SetParent` 带上级）一律失败（`ErrNoPlugins`），不会跳过任何检查。服务端角色从 `app.Host.DevicePlugins` 取得它，管理接口登记或挂接设备时传给 `device.Options`，取不到属于服务端故障（500）。适配器对设备号、地址、配置的拒绝分别是 `ErrDeviceKey`、`ErrAddress`、`ErrProtocolConfig`（都是 `ErrInvalid`）；检查本身做不了（`ErrUnchecked`）不算拒绝。管理接口把协议不一致报为 `device.protocol_mismatch`、能力不能服务下挂设备报为 `device.not_behind_gateway`（均 409），地址、设备号、配置错误报为对应字段的 422。
- 注册表提供：列出网关的下挂设备（按地址排序）、按（网关，地址）找到设备、挂上或摘下。挂上、移动或摘下都会清掉它的在线状态。

下挂设备自己没有连接，由网关的会话代表它：

- **能力看设备自己的产品**：不带 `sub` 的消息和调用，只交给连接设备的产品列出的能力；带 `sub` 的，只交给该下挂设备的产品列出的能力（按它的顺序），由能力处理的服务调用同样如此。能力要实现 `capability.SubDeviceCapability` 并返回真，才会服务下挂设备（`telemetry` 能，`voice` 不能）；不能的能力不会为下挂设备挂载。只有下挂设备的产品才列出的能力，在第一次遇到这样的设备时挂到网关的会话上，每个会话一次；挂接失败只记日志和指标（`aiiot_gateway_capability_attach_failures_total`），不结束网关会话，下次重读下挂清单后再试。能力通过会话的 `SubDevice` 拿到下挂设备及其产品（与清单一起缓存，改产品最迟约 1 分钟生效）。
- 它自己来连接时一律拒绝（403），不管出示什么凭据；已经连着的设备被挂到网关下后，下一次刷新在线状态时断开。
- **上行**：带 `sub`（地址）的消息由会话解析成设备。地址上没有登记设备，或设备、产品已停用，消息丢弃并计数（指标 `aiiot_gateway_sub_device_messages_dropped_total`）。会话缓存网关的整份下挂清单，最长 1 分钟；遇到不认识的地址最多每 10 秒重读一次，所以新登记的设备最迟约 10 秒后可用。
- **激活**：状态为 `registered` 的下挂设备，要有证据表明它确实在：一次带有至少一个质量不是 `bad` 的值的属性上报，或一条在线（`online` 为真）的 `presence`。全是 `bad` 的上报（适配器用它表示“这个地址没有应答”）、离线的 `presence`、事件和应答都不激活。
- **在线**：`online` 对下挂设备表示“网关说它有应答”，只由带 `sub` 的 `presence` 消息改变，上报数据本身不改变它。`connection_id` 记网关的连接标识，因此旧连接的断开不会冲掉新连接写下的状态。网关在线期间刷新它的 `last_seen_at`；网关断开时，下挂设备一次性置为离线。
- **下行**：调用方始终用下挂设备自己的 id，由下行客户端换成（网关，地址）。换算有缓存，网关会话在发送前向注册表核对该地址上仍是这台设备，不是就让客户端重新查找，不会错发给别的设备。

前两条里的“同时有无”“地址唯一”“不是自己”“同一租户”和删除限制由数据库保证；“只有一层”由注册表保证，改上级一律经过它。

### DeviceGroup 设备分组
`id`、`parent_id`（上级分组，可空；只能经 `device.Registry.UpdateGroup` 移动：先写被移动的分组，再从新上级往上逐级写读，保证不成环；层级至多 32，移动时连同子树的高度一起算）。设备与分组的名称、分组的 `kind` 至多 100 个字符（`device.ValidName`）、`name`、`kind`（自由文本，如项目、站点；默认空串）。分组是租户内的一棵树，用来给没有 App 用户的设备表达归属。还有设备或子分组时不能删。

### DeviceBinding 设备绑定
`id`、`device_id`、`user_id`、`role`（`owner` / `member`）。一台设备只有一个 `owner`。解绑规则见“存储层规则”。

### ActivationCode 激活码
`code`（6 位数字）、`device_id`、`challenge`、`expires_at`（签发后 10 分钟）、`used_at`、`used_by`。

### ClaimCode 认领码
`id`、`device_id`、`code_hash`（SHA-256，不存原码）、`expires_at`（可空）、`used_at`、`used_by`、`revoked_at`。每台设备至多一个未使用且未撤销的码。随设备级联删除。规则见 [app-framework.md](app-framework.md)。

### DeviceShadow 设备影子
`device_id`、`reported`（JSON）、`desired`（JSON）、`failed`（JSON）、`version`（每次变更加一）。`desired` 只有正在送往设备的值：写属性的指令失败、过期、被撤销或被清理时，它带的值随之删除；设备确认后也会清掉。

`failed` 按属性记下这次放弃的原因，每个属性至多一条：`command`（带这个值的指令）、`code`（原因代码，知道后填上）、`at`、`was`（当时上报的值）。代码从指令读出：指令记录的错误代码，或 `expired`（过期）、`cancelled`（运维撤销）、`refused`（设备拒绝而没有可记的代码）、`unknown`（指令已被清理）。再次写这个属性时删除；设备此后上报了这个属性（时间晚于失败时间，或值与 `was` 不同），这条记录就彻底删除，值以后回到 `was` 也不再出现；质量为坏的值不算上报。上报频繁的设备，失败原因因此很快消失。App 影子和后台的设备数据（`GET /devices/{id}/data`）都带它。

### DeviceManifest 设备上报的功能
`device_id`（唯一）、`services`（JSON，与物模型的服务同一格式）、`discovered_at`（最近一次取到完整清单的时间，清单没变也更新）。设备最近一次完整上报的服务，每次整体替换；从未上报过、或不再上报的设备没有这一行。主人解绑时删除，也随设备级联删除。与产品声明的合并规则见 [device-tools.md](device-tools.md)。

### Agent 角色（智能体）
`id`、`owner_user_id`（为空表示租户提供的模板，非空表示用户自建）、`name`、`avatar_url`、`description`、`persona_prompt`（人设）、`greeting`（开场白）、`wake_reply`（唤醒后是否应答，默认开；应答用开场白，没有开场白用一句短语。后台角色模板的 `wake_reply` 和 `aiiotd agent create|set --wake-reply` 可以改，只改模板。App 用户的角色是从头创建的，不从模板复制，取默认值“开”，App 接口不提供修改）、`language`（如 `zh-CN`；默认为空，表示跟随设备上报的语言，设备没有上报时用租户的默认语言）、`voice_id`、`llm_profile_id`、`memory_enabled`、`is_template`。

### 链路加密与控制

- 每条设备连接都标记是否加密：WebSocket 在本进程终结 TLS，或受信代理（`xiaozhi.trusted_proxies`）用 `X-Forwarded-Proto` 声明 `https`/`wss` 时算加密，来自其他地址的该请求头忽略；DTU 在 TLS 监听上连入时算加密。标记写在 `Device.link_encrypted`（下挂设备记网关连接的值）。
- 连接没有加密时，下发给设备的消息**默认拒绝**，只有明确列出的不算控制（清单在 `internal/gateway/session/gate.go`，新消息类型在加进去之前一律拒绝）：媒体帧和开关、唤醒词、字幕文本、表情、在线状态、对设备请求的应答；MCP 的 `initialize`、`notifications/initialized`、`tools/list`、`ping` 和应答（`tools/call`、其他方法、解析不了或有歧义的内容算控制）；适配器经 `protocol.NativeClassifier` 声明无害的原生消息（其余原生消息算控制）。适配器自己发的握手和告别不经过这里。控制被拒绝时：应答错误代码 `link_not_encrypted`（Go 中为 `core.ErrLinkNotEncrypted`），不向设备发送任何东西，调用方不应重试；排队指令记为 `failed`。指标 `aiiot_gateway_control_refused_total{adapter,transport}`，每个会话只记一次警告日志；如果握手带了 `X-Forwarded-Proto` 但因来源不是受信代理而被忽略，这条日志会提示 `xiaozhi.trusted_proxies`。玩具同样适用：`ws://` 或未登记的反向代理下，对话照常，属性写入和工具调用被拒绝。App 接口调用服务时返回 `device.service_failed`，`detail` 带 `link_not_encrypted`；App 写属性仍返回 200 和影子，指令记为 `failed`，值从 `desired` 里消失，原因记在 `failed`。
- 放开与否看**连接设备**的产品（网关下挂设备看网关的产品）的 `allow_plaintext_control`，每次控制时读库，改动立即生效。管理接口在产品上读写这个开关（需产品管理权限，写审计并记下新值），设备上给出 `link_encrypted`，只在设备在线时有意义，离线为 `null`。

### VoiceProductSetting / VoiceDeviceSetting 语音能力的设置
语音能力自己的表，让其他品类的产品和设备不带任何语音字段；以后的设置（如 `voice_lock`）也放这里。
- 产品级：`product_id`（唯一）、`default_agent_id`（可空）。
- 设备级：`device_id`（唯一）、`agent_id`（可空）。

一台设备用哪个角色：设备级的 `agent_id` → 所属产品的 `default_agent_id` → 没有角色（用系统默认行为）。没有对应的行与字段为空等价。

### WakeWord / WakeModel / WakeStat / WakeConsent / WakeCheckConsent / WakeSample 唤醒词

行为见 [wake-word.md](wake-word.md) 的 7.6。

- `WakeWord`：产品下的唤醒词（`text`、`language`、`status`）。`WakeModel`：某个唤醒词的模型版本（`version`、`engine`、`chip`、`notes`、`state`、`blob_key`、`size`、`sha256`）。产品用哪个版本、默认灵敏度、是否二次确认在 `VoiceProductSetting`；主人选的灵敏度在 `VoiceDeviceSetting`。
- `WakeStat`：按产品、日期、模型版本、固件版本、灵敏度的计数，不含音频和文字。
- `WakeConsent`：设备主人对某一版说明的同意（`granted_at`、`revoked_at`），一台设备同时至多一条有效的。撤回的记录保留。
- `WakeCheckConsent`：主人同意把唤醒音频发给语音厂商做二次确认，字段同上另记语音厂商（`provider`），换厂商后不再有效；与录音同意互不代替。发送前现读。两项同意由 `internal/device/hands.go` 的同一个函数结束：换手、停用账号、删除。
- `WakeSample`：经同意收集的一段唤醒音频，带到期时间；`consent_id` 记录它在哪次同意（及说明版本）下收集，永不改写。新版说明的同意不自动覆盖旧录音，只有请求里带 `include_earlier` 时另记一条 `covered_by_id`；未覆盖的不导出，到期或撤回时删除。加锁顺序：用户、设备行、同意。

### Voice 音色
`id`、`provider`、`provider_voice_id`、`name`、`gender`（`female` / `male` / `child` / `neutral`）、`language`（必填的语言标识，没有默认值）、`sample_url`、`tags`、`enabled`；`kind`（`preset` 默认 / `cloned`，不可改）、`owner_user_id`（复刻音色的归属用户，预置音色为空，不可改，由数据库检查）、`status`（`training` / `ready` 默认 / `failed`）、`failure_code`、`sample_key`（复刻音色试听录音的对象存储键）、`consented_at`；复刻另有 `credential_id`（做出它的合成配置）、`recording_key`（录音，用完即删）、`request_key`（请求幂等键的哈希）、`submitted_at`、`trainings_before`（提交前记下的可训练次数，用于重启后不重训）、`filler_keys`（按语言存放的过场话音频）、`filler_due`、`filler_tries`（过场话重试）、`lease_until`（worker 租约）。复刻音色只有归属用户能看到。品牌的 `voice_clone_limit` 是每人上限。

### VoiceSlot 音色位
`id`、`tenant_id`（空表示平台的）、`credential_id`（列着它或最后列过它的配置）、`provider`、`speaker_id`、`state`（`free` / `held` / `releasing`）、`voice_id`、`listed`（管理员登记的；厂商不需要音色位时为假）、`removed`（已从清单移除，记录保留）、`unusable`（删除的声音仍在厂商处，永不再用）、`trained`、`trainings_left`、`overwrite_before`、`release_at`、`free_after`、`attempts`。（`provider`、`speaker_id`）唯一：不论哪套配置列着它，一个音色位只有一行，两个声音不会同时占用；占用靠带条件的更新，多节点不会把一个位给两个人。见 [voice-cloning.md](voice-cloning.md)。

### FamilyMember 家庭成员
`id`、`owner_user_id`、`name`（1–16 字）、`role`（`adult` / `child`）、`avatar_url`。是档案不是账号；每个账号至多 10 个。

### ImageUpload 上传的图片
`id`、`user_id`、`blob_key`。图片重新编码（去掉元数据，最长边 1024）后存对象存储。引用它的 `avatar_url` 字段里存 `upload:<键>`，读接口时换成 24 小时有效的签名地址，地址的片段部分（`#` 之后）是上传记录的 id，客户端原样交回即可识别；其他值（如运维填的外部地址）原样返回。超过 24 小时且本人的资料、角色、成员都没有引用的图片，在本人下次上传时清理。

### ProviderCredential 厂商配置
`id`、`kind`（`asr` / `llm` / `tts` / `vision` / `speaker` / `sms` / `email` / `push`）、`provider`（`doubao`、`anthropic`、`openai_compat`、`smtp` 等）、`name`、`config`（JSON：地址、模型名等非敏感项）、`secret`（密文，接口永不返回）、`enabled`、`is_default`、`languages`（这份配置是哪些语言的默认；为空表示不限语言）、`tested_at`、`test_reason`、`ok_since`（最近一次连接测试的结果）。

`tenant_id` 为空的行是**平台默认**配置，只有 `tenancy.Bypass` 能读写；每个种类最多一个默认、名称唯一（部分唯一索引）。`Tenant.platform_services`（默认否）决定租户能否使用它们。取用规则只在 `internal/serviceconf`：某种类租户有自己的行（停用的也算）就只用自己的，否则在允许时用平台的，运行中没有回退；看图模型依次取租户的看图、租户的大模型、平台的看图、平台的大模型。角色的 `llm_profile_id` 只能指向本租户的行。平台级操作的每条语句都带 `tenant_id IS NULL`，否则旁路会让它碰到所有租户的行。密钥的附加认证数据绑定所属租户（平台行为空 UUID）和行 id。

`UsageRecord.source`（`tenant` / `platform`）记这份用量用的是谁的账号，唯一键是（租户、日期、设备、来源）。

### ChatSession 会话
`id`、`device_id`、`agent_id`、`user_id`（会话发生时的设备主人）、`started_at`、`ended_at`、`turn_count`、`summary`。

### ChatMessage 消息
`id`、`session_id`、`role`（`user` / `assistant` / `tool`）、`text`、`audio_key`（对象存储键，可空）、`emotion`、`tool_name`、`latency_ms`（JSON：各环节耗时）、`created_at`。

### Firmware 固件
`id`、`product_id`、`version`（点分整数，如 `2.6.1`）、`component`（固件所属部件，如应用或系统镜像；空串是设备的主固件；不可改）、`board_type`（空串为所有板型）、`kind`（`esp` / `binary`）、`chip`、`project_name`、`min_version`、`blob_key`、`size`、`sha256`、`release_notes`（BCP 47 语言到文本）、`status`（`draft` / `released` / `withdrawn`）、`released_at`。发布后文件不改。规则见 [firmware.md](firmware.md)。

### OTACampaign 升级任务 / OTARecord 升级记录
任务：`id`、`name`、`firmware_id`、`target`（`all` / `percent` / `devices`）、`percent`、`device_ids`、`reinstall`、`restart`、`window_start`、`window_end`、`timezone`、`failure_percent`、`failure_minimum`、`status`（`draft` / `running` / `paused` / `done`）、`pause_reason`、`started_at`、`finished_at`。
记录（每台设备每个固件一行，每个部件至多一个未结束的）：`id`、`device_id`、`firmware_id`、`component`、`campaign_id`（可空）、`source`（`campaign` / `owner` / `operator`）、`from_version`、`to_version`、`status`（`pending` / `offered` / `downloading` / `succeeded` / `unverified` / `failed` / `cancelled`）、`force`、`attempts`、`failures`、`error`、`requested_at`、`offered_at`、`fetched_at`、`restarted_at`、`awaiting_restart`、`finished_at`。
设备另有 `component_versions`（其他部件的版本，JSON）。

### PendingCommand 待下发指令
发给可能不在线的设备的指令。`id`、`device_id`（下挂设备用它自己的 id）、`kind`（`service` 服务调用，默认；`property_set` 写属性；不可改）、`service`（服务 id；`property_set` 时为空串，由数据库检查）、`arguments`（JSON，默认 `{}`；`property_set` 时是按属性 id 的值）、`status`（`pending` 默认 / `delivered` / `succeeded` / `failed` / `expired` / `cancelled`）、`result`（JSON，可空）、`error`（给人看的英文说明）、`error_code`（失败原因的代码，默认空串）、`expires_at`、`delivered_at`、`finished_at`（后两项可空）、`created_by`（自由文本，可空串）。按（`device_id`，`status`）建索引。

投递规则：

- 设备在线时立即投递，否则等它（或它的网关）下次连上。同一条连接上按创建先后一条一条地投递，每条最多等 30 秒；投递在单独的协程里进行，不耽误设备自己的消息。
- **每条指令最多发送一次。** 会话先用条件更新把 `pending` 改成 `delivered` 抢到它，再发送；只有当前连接能抢。发送前就发现设备还没准备好（`core.ErrNotReady`，如还不知道它有哪些工具）时退回 `pending`，之后再投递。抢到之后、收到应答之前断线或节点退出，指令记为 `failed` 并写明原因，**不会重发**：写操作重复执行不安全，设备是否已经执行由发起方判断。
- 应答成功为 `succeeded`，设备报错、超时、协议不支持为 `failed`。
- 过期的指令不会下发：投递时遇到就标为 `expired`，另有清理函数（`downlink.SweepCommands`），worker 角色每分钟调用一次，它同时把节点崩溃后停在 `delivered` 的指令记为 `failed`。
- `failed` 的指令由会话记下 `error_code`，结果只按代码判断，不解析文字。设备或适配器给出的代码原样记录（须是小写字母开头、由小写字母数字 `_` `.` 组成、至多 64 个字符，否则只留在 `error` 里）；平台的代码在 `internal/core`：`link_not_encrypted`、`unsupported`（没有发出）、`no_reply`（超时）、`connection_lost`、`platform_error`。`no_answer` 表示适配器已发出但无法确认。`no_answer`、`no_reply`、`connection_lost`、`platform_error` 意味着可能执行了也可能没有；适配器无法确认时必须用 `no_answer`。
- 物模型是否允许写某个属性，由创建指令的一方检查（见下面的“按物模型检查”）。
- 没有消息总线的进程（如运维命令 `device write`）用 `downlink.Enqueue` 只把指令存库；持有设备的节点最迟一个 `gateway.command_check_interval` 后发现它，或在下次连接时投递。

### UsageRecord 用量
按租户、设备、自然日（租户 `timezone` 的自然日）聚合：`day`、`device_id`、`asr_seconds`、`tts_chars`、`llm_input_tokens`、`llm_output_tokens`。

### 采集能力（`telemetry`）的数据

设备**自己的产品**的 `capabilities` 里有 `telemetry` 时，它上报的属性被记录下来：直接连接的设备看它的产品，下挂设备看下挂设备的产品（与网关产品无关），属性定义和告警规则也按这个产品。能力只认统一消息，与协议和品类无关。

**记录规则**

- 运维用 `product create/set --model-file` 给出物模型。改动对直接连接的设备在下次连接时生效，对下挂设备最迟 1 分钟生效。
- 只记录物模型里声明过的属性，按声明类型转换：`bool` 接受布尔、0/1 和它们的字符串形式；`int`、`float` 接受数和数字字符串（`int` 不接受小数）；`string`、`enum` 存文本（至多 4 KiB）；`json` 只进最新值（至多 16 KiB），不进时序。不符合的丢弃并计数（指标 `aiiot_telemetry_values_dropped_total`，`reason` 标明原因）。不按 `min`、`max` 过滤。
- 上报没有时间时用到达时间；时间精确到毫秒。比到达时间超前 10 分钟以上的：实时数据改记到达时间（指标 `aiiot_telemetry_future_times_total`），补传数据丢弃。
- 质量：`bad` 记一个没有值、质量为 `bad` 的样本，使曲线能区分“读失败”和“没有采”；`uncertain` 连值一起保存。
- 每个会话先缓冲再成批写（默认最长 0.5 秒或 500 个值，会话结束时写完）；缓冲至多 8192 个值，存储跟不上时丢弃并计数。写库失败的数据丢弃并计数，不重试，也不结束设备会话。

**代码分工**：与会话无关的部分（按物模型转换、记录最新值、判断规则、查询和管理）在 `internal/telemetry`，运维命令和以后的后台接口用它；`internal/capability/telemetry` 只负责挂到会话上缓冲和写入。

**时序数据**（时序接口 `internal/infra/tsdb` 的内置驱动 `store`，两张表）

- `TelemetrySeries` 序列：整数 `id`、`device_id`、`property`，（租户、设备、属性）唯一。第一次写入时创建。
- `TelemetrySample` 样本：整数 `id`、`series_id`、`at_ms`（Unix 毫秒，UTC，设备时间）、`received_ms`（服务器收到的时间）、`value`（数值，布尔为 0/1，可空）、`text`（字符串和枚举，可空）、`quality`（空串为好）。为了窄，不重复设备和属性，没有 `created_at`、`updated_at`。（序列，时间）唯一：同一样本重发只保留**先到**的那个。
- 时序库按设计独立于关系库（以后的驱动是外部数据库），所以**没有指向设备的外键，删设备不会连带删除时序数据**。删除设备时必须调用接口的 `DeleteDevice`（分小批删除）：后台删除设备在事务提交后调用；调用失败只记错误日志，数据库里已经没有这台设备，残留的样本靠保留期限清理。
- **保留期限**：配置项 `tsdb.retention`（如 `2160h`；至少 `1h`；默认 `0` 表示永久保留）。设了之后，worker 角色启动时和此后每小时用接口的 `DeleteBefore` 按序列分批删除更早的样本（空了的序列行保留），删除条数见指标 `aiiot_telemetry_samples_expired_total`，有删除时记一条日志。只删时序样本，最新值和告警不受影响。按租户设置期限尚未实现。

**最新值**：值放在 `DeviceShadow.reported`（它本来就是“属性当前值”的唯一出处，不在键值存储里另存一份；单机模式的键值存储在进程内存里，重启即失，运维命令也读不到）。影子里没有时间和质量，这两项记在能力自己的 `TelemetryState`：`device_id`（唯一）、`properties`（属性 → `{at_ms, received_ms, quality}`）、`version`（并发写用它做比较交换）。两者在同一事务里更新。补传、`bad`、以及比该属性现有时间更早的值不改变最新值。

**告警规则 AlarmRule**

`id`、`product_id`、`device_id`（可空，收窄到一台设备）、`property`（数值或布尔属性）、`comparison`（`gt`、`gte`、`lt`、`lte`，即 `>`、`>=`、`<`、`<=`）、`threshold`（触发阈值）、`clear_threshold`（恢复阈值：`>`、`>=` 时不高于触发阈值，`<`、`<=` 时不低于）、`severity`（`info`、`warning` 默认、`critical`）、`enabled`。

**告警 Alarm**

`id`、`rule_id`（规则删除后为空）、`device_id`、`property`、`severity`、`active`（是否仍在发生）、`raised_at`（服务器收到触发值的时间）、`first_at`、`last_at`、`count`、`value`（触发时的值）、`cleared_at`、`acknowledged_at`、`acknowledged_by`。“仍在发生”和“已确认”相互独立，先确认者保留。同一（规则、设备、属性）至多一条未结束的告警，由部分唯一索引保证。

- 只用**当前**值判断：补传、`bad`、过时的值和缺失的属性都让状态保持原样；`uncertain` 的值照常参与。
- 满足触发条件且没有未结束的告警时新建一条（`count` = 1）；已有时，时间更晚的满足条件的值使 `count` 加一并更新 `last_at`。`count` 是满足条件的样本次数。
- 值**越过**恢复阈值（`>`、`>=` 时小于它，`<`、`<=` 时大于它）才恢复；停在两个阈值之间或恰好等于恢复阈值时保持。恢复后再次满足条件是一条新告警。
- 会话缓存规则最长 30 秒。停用的规则不再判断，它已经触发的告警保持原样。删除规则时，它未结束的告警置为已结束，告警记录保留。
- 通知、持续时间、生效时段和表达式尚未实现。

**易手与补传的已知限制**
- 后加入的成员看不到加入时已经在持续的告警。
- 设备时钟偏快时，补传数据可能绕过“按较早时间算”的规则。
- 参与比较的时间可能来自不同节点，各节点时钟必须同步。

### AuditLog 审计
`id`、`actor_type`（`admin` / `user` / `system`）、`actor_id`、`action`、`target_type`、`target_id`、`detail`（JSON）、`ip`、`outcome`（`success` 默认 / `failure`）。记录登录、退出、登录失败和后台的每个写操作；`detail` 里不放密码、验证码和令牌。

## 存储层规则

表结构在 `internal/infra/store/schema`，下面是落地时定下、上面各实体没有写明的规则。

**补充的表和字段**

- `RefreshToken`（App 用户）与 `AdminRefreshToken`（后台账号）：`token_hash`、`family_id`、`expires_at`、`used_at`（已轮换）、`revoked_at`（已作废）、`ip`、`user_agent`。只存哈希；同一 `family_id` 内旧令牌在 30 秒宽限期之后被重用时整族作废。一次登录对应一个 `family_id`。
- `Device.connection_id`：设备连上时写入本次连接的标识并置 `online`；断开时只有标识仍相同才清 `online`，迟到的断开事件因此无害。`last_seen_at` 每隔几分钟刷新一次（不是每包），长时间没刷新的设备由后台任务判为离线（节点被杀时只能靠它）。各节点时钟会有偏差，所以墙上时间只用来挑可疑的设备（超过 1.5 个 `gateway.presence_interval` 未刷新）；判定依据是清扫者用自己的单调时钟看到 `last_seen_at` 又有 1.5 个间隔没动过，默认下约 9 分钟，之后若连接其实还在，下次续期会把设备认领回来。在线设备的列表和计数都查数据库。
- `Product.is_default`：每个租户至多一个，用于按域名到达、不带产品标识的设备。

**告警推送的表**（规则见 [push.md](push.md)）：`PushPhone`（`token` 是密钥类数据，不记日志、接口不返回；`session_id` 是登记它的那次登录）、`PushPreference`、`PushMute`、`PushEvent`（发件箱，与告警同一事务写入）、`PushQueue`（按人的租约）、`PushDelivery`。退出登录、停用、注销账号时删除手机；注销还删除偏好、静音和投递记录。

**语言与地区的取值**

语言标识必须是规范写法的 BCP 47（`zh-CN`，而不是 `zh-cn` 或 `zh_CN`），国家代码是两位大写，时区是 IANA 名；不合规的写入被拒绝。

**设备令牌的代号**

设备令牌有效期长（固件只在开机时取一次），靠代号作废：签发时写入设备当前的 `credential_epoch`，连接时与库里的值不一致就按未认证拒绝；没有带代号的认证结果同样拒绝。解绑设备时代号加一，并让现有会话结束。

**换了客户端标识的设备**

擦除或整片重刷过的小智设备会带着新的 `client_id` 回来。要保护的是绑定：

| 设备 | 另一个客户端标识签到时 |
|---|---|
| 未激活 | 以最后签到者为准：记下新标识，换发激活码（产品要求证明且别人已通过时仍要先证明） |
| 已激活、没有任何绑定 | 直接接纳：换成新标识，`credential_epoch` 加一作废旧令牌 |
| 已激活、有绑定 | `foreign`：不给令牌、不给激活码，什么都不改。指标 `aiiot_xiaozhi_foreign_client_checkins_total`，日志每台设备每 10 分钟至多一条，不含客户端标识 |
| 已激活、没有绑定，但记有序列号、产品要求证明或为预登记、或挂在网关下 | 同样是 `foreign`：凭密钥证明取回（`Reclaim`），或由运维重置 |

**运维重置**（`aiiotd device reset <设备号或 id> [--yes]`，`device.Registry.Reset`）：让设备回到“从未激活”。与 `owner` 解绑删除同样的内容（同一段代码），另外清掉客户端标识、删除全部激活码、`credential_epoch` 加一；设备行、产品、序列号、分组保留（有人持有的设备清掉名称，无人持有的保留），停用的仍停用。有绑定时不带 `--yes` 会拒绝，只列出数量。写审计 `device.reset`。之后任何客户端标识签到都拿到新激活码（预登记产品则由下一次连接直接激活）；正在进行的会话：后台接口立即通知它结束；命令行在外部 NATS 总线上同样立即通知，内置总线不接受进程外连接（或总线连不上），会话在下一次续期时结束，最长等待 `gateway.presence_interval`（默认 3 分钟），命令输出里会说明。

后台做同一件事是 `POST /devices/{device_id}/reset`（权限 `device.reset`）。设备有绑定时必须在 `confirm` 里重填设备号，否则 409 `device.bound`。

**删除设备**（`POST /devices/{device_id}/delete`，权限 `device.delete`，`device.Registry.Delete`）：在运维重置删除的内容之外，再删告警、只针对这台设备的告警规则、升级记录和设备行本身，事务之后删时序数据；用量和审计保留。有绑定时同样要重填设备号；网关下还有设备时拒绝（409 `device.has_devices_behind`）。写审计 `device.delete`，记设备号、产品和删除数量。

**批量导入**（`POST /devices/import`，权限 `device.manage`）：JSON 数组或 CSV，至多 1000 台、2 MiB。逐行按登记的规则检查，在一个事务里登记：有一行不通过或 `dry_run` 就整体回滚，返回逐行报告；不做部分导入。只适用于预登记的产品。网关可以和下挂设备在同一批里（先处理不挂网关的行）。成功时写一条审计 `device.import`，只记数量和产品标识。

**唯一性**

| 范围 | 字段 |
|---|---|
| 全局 | 租户 `slug`、产品 `key`（不可改）、品牌 `app_key` 与 `custom_domain`、后台账号 `username` 与 `email` |
| 租户内 | 用户手机号、用户邮箱、音色 `(provider, provider_voice_id)`、厂商配置 `(kind, name)`、每种 `kind` 至多一个默认配置 |
| 产品内 | `device_key`、固件 `(component, board_type, version)` |
| 产品内（语音） | 一行产品级语音设置 |
| 设备内 | 一个 `owner`、一个影子、一个未使用的激活码、一行设备级语音设置、一行 `TelemetryState` |
| 时序 | 每个设备、属性一个序列；每个序列每毫秒一个样本 |
| 告警 | 每个（规则、设备、属性）一条未结束的告警 |
| 网关内 | 下挂设备的 `address` |
| 成对 | 每个用户与设备一条绑定、每个升级任务与设备一条记录、每个租户每天每设备一条用量 |

激活码在租户的未使用激活码里唯一；过期未用的码仍占着号，签发新码前要先删掉。

**空值与取值**

- 文本列一律非空，默认空串；只有“没有”本身有含义时才允许为空（无归属、从未上线、尚未使用）。
- `tenant_id` 只在平台级后台账号、它们的令牌和平台级审计记录上为空；`platform_admin` 角色必须没有租户。
- 邮箱、用户名、`slug`、域名必须已经是小写且去掉首尾空白，否则拒绝，不做自动转换。
- 角色模板（`owner_user_id` 为空）与用户自建角色互斥。App 用户必须有手机号或邮箱；注销后状态为 `deleted`，保留这一行并清空两者，同一手机号可以重新注册。
- `UsageRecord.day` 是 `YYYY-MM-DD` 文本。`thing_model` 和影子里的值按原始 JSON 保存，大整数不丢精度。

**删除**

- 删设备会连带删除它的绑定、激活码、影子、会话、消息、升级记录、语音设置、待下发指令、采集状态、告警和收窄到它的告警规则；用量保留，时序数据不随之删除（见“采集能力的数据”）。还有下挂设备的网关不能删。
- 还有设备或固件的产品不能删；删产品连带删除它的语音设置和告警规则。
- 还有设备或子分组的分组不能删。
- 被引用的角色不能直接删：先在同一事务里清掉语音设置里的 `agent_id`、`default_agent_id` 和会话的 `agent_id`，再删。

**网关下挂设备的访问**：下挂设备没有自己的绑定，看网关的绑定（`internal/device/access.go`，App 的每个操作都经过它）。设备易手时清掉什么、移动何时需要确认，见 [app-framework.md](app-framework.md) 的“设备易手”。

**解绑**

- `member` 解绑：只删自己的绑定，会话记录不动。
- `owner` 解绑（设备重置）：删除全部绑定、影子（含未确认的期望值）、最新值的时间与质量（`TelemetryState`）、设备上报的功能（`DeviceManifest`）、语音设置、未使用的激活码，以及这台设备的全部会话、消息和录音（与其余重置在同一事务里删除，录音文件提交后清除）；`pending` 指令改为 `cancelled`；清掉名称和激活时间，进行中的告警关闭，下挂设备一并结束原持有，状态回到 `inactive`（运维停用的保持 `disabled`），`credential_epoch` 加一，在线状态清除，现有会话随即结束。
- 保留：设备号、客户端标识、序列号、分组；时序数据、告警记录与告警规则、用量（属于租户的运营数据，新持有人看不到之前的部分）。
- 解绑后，还在排队写库的对话不再保存：写入前在同一事务里核对会话开始时的那条绑定还在、账号未注销。以后会话里保存照片时，解绑要一并删除照片（见 `docs/plan-phase1.md`）。

**待删除的文件** `BlobDeletion`（`blob_key`）：删除引用文件的行时在同一事务里记下对象键，提交后立即删除（不随请求取消而中断），删不掉的由 worker 角色每分钟重试，删掉后记录随之删除。

**注销账号**

- 删除：刷新令牌、本人的全部绑定（`owner` 的设备按上面重置）、自建角色、复刻音色及试听录音、家庭成员、上传的图片、`user_id` 是本人的会话与消息及录音。
- 匿名化保留：`EndUser` 行，状态 `deleted`，手机号、邮箱、密码、昵称、头像、语言、国家、最近登录时间全部清空（激活码和审计记录引用它）。
- 保留：审计记录、用量、时序数据。

**不进数据库的**

- 短信验证码、`Idempotency-Key` 的结果、限流计数：放键值存储，带过期时间。
- 音色按租户保存；平台内置的音色目录在创建租户时复制一份进去。

**租户隔离**

- 请求、消息或设备会话进入进程时，用 `tenancy.WithTenant` 绑定一次租户，然后把 `ctx` 一路传下去。没有绑定也没有声明越权的 `ctx`，任何读写都会报错。
- 确实要跨租户的地方（设备首次按产品 `key` 查归属、登录前按 `app_key` 查品牌、后台账号登录、平台管理员、后台任务）用 `tenancy.Bypass(ctx, 原因)`，原因只能在 `tenancy` 包里登记。
- 租户表之间的外键在数据库里是 `(tenant_id, x_id)` 复合键，即使越权写入也无法指向别的租户的行。表指向自己的这种键（设备的上级、分组的上级），PostgreSQL 要求先有 `(tenant_id, id)` 唯一索引，所以迁移里用 `ALTER TABLE` 在建表之后添加（见 `migrations/selfref.go`）。
- 不写原生 SQL，不用 ent 的 upsert（按全局唯一键冲突时可能改到别的租户的行）；计数类更新用“先更新，没有则创建，冲突再重试”。

## 角色定制

- **品牌方定制**：品牌方（租户）在管理后台维护模板角色（`is_template`，没有归属用户）。该品牌的所有 App 用户都能看到并选用，但不能修改。品牌之间互相看不到。
- **平台预置**：平台方准备一套预置角色，新建租户时复制成该租户的模板，之后各改各的，互不影响。
- **出厂默认**：每款产品有默认角色（`VoiceProductSetting.default_agent_id`），设备没有选过角色（`VoiceDeviceSetting.agent_id`）时用它。
- **家长自建**：品牌的功能开关里有 `custom_agents` 时，App 用户可以新建角色，修改和删除自己的角色。没有这一项时，新建和修改被拒绝，App 不显示这些入口；已有的自建角色保留，仍可选用和删除。默认开启。
- 随 M2 要补：限定某款产品可选用哪些模板角色；角色可用的工具清单。

## 声音复刻与声纹要补的实体

方案见 `docs/plan-phase1.md` 的“语音管线”。对应的 App 接口已写进契约（见下文“App 接口清单”）；下列字段还没有落表，随 M2 落表后移到上面各实体里。

| 实体 | 字段 | 说明 |
|---|---|---|
| Voiceprint（新） | `member_id`、`model`、`enrolled`、`vector`、`observed`、`sample_count`、`consented_at`（三个向量加密存储，见 [voiceprint.md](voiceprint.md)） | 成员的声纹：登记时的基准向量、经玩具端语音校准后的当前向量，以及产生它们的模型；换模型后状态为 `needs_enrolment`，要重新登记 |
| VoiceDeviceSetting | `voice_lock` | `off`（默认）/ `soft` / `strict`：是否只回应登记过的人 |
| ChatMessage | `speaker_member_id`、`speaker_name`、`speaker_sure` | 认出的说话人及其当时的称呼，可空；删除成员或声纹时清掉 id、保留称呼 |
| ChatMemory（新） | `session_id`、`member_id`、`summary` | 按成员的记忆摘要，见 [voiceprint.md](voiceprint.md)；`ChatSession.summary` 是全家的 |
| Brand | `voice_clone_limit`、`terms_version`；`features` 里的 `voice_clone`、`voiceprint` | 每个账号可复刻的数量；协议版本；两项功能的开关 |

## App 接口清单（`/api/app/v1`）

接口的唯一依据是 `api/openapi/app-v1.yaml`（请求、响应、错误码都在里面）；下表只是索引，两者不一致时以契约文件为准，并回来改这里。

| 方法与路径 | 说明 |
|---|---|
| `GET /brand` | 按 `X-App-Key` 取品牌配置（含语言、区号、地区列表、协议版本、复刻上限），无需登录 |
| `POST /auth/sms/send` | 发送登录验证码，`{phone}` |
| `POST /auth/sms/login` | 验证码登录，未注册则自动注册，`{phone, code}` → 令牌对 |
| `POST /auth/email/register` | 邮箱注册，`{email, password, nickname}` |
| `POST /auth/email/login` | 邮箱密码登录 |
| `POST /auth/refresh` | 用 refresh token 换新令牌对 |
| `POST /auth/logout` | 作废当前 refresh token |
| `GET /me` · `PATCH /me` | 读取、修改昵称、头像、语言与国家 |
| `POST /uploads/images` | 上传图片（头像等），JPEG / PNG / WebP，至多 5 MiB，返回可填进 `avatar_url` 的地址 |
| `DELETE /me` | 注销账号（应用商店要求），解绑名下设备 |
| `GET /devices` | 我绑定的设备（下挂设备不在其中），带卡片展示、卡片属性最新值和告警数 |
| `GET /devices/{id}/children` | 网关下挂的设备 |
| `GET /devices/{id}/history` | 一个属性的历史（采样点或分桶） |
| `GET /alarms` · `GET /devices/{id}/alarms` | 我的告警、一台设备的告警 |
| `POST /alarms/{id}/acknowledge` | `owner` 确认告警 |
| `POST /devices/bind` | 用激活码或认领码绑定，`{activation_code, name?}` |
| `GET /devices/{id}` · `PATCH /devices/{id}` | 详情（含物模型的属性定义 `properties`：名称、类型、范围、步长、枚举选项）；修改名称、当前角色、`voice_lock` |
| `DELETE /devices/{id}/binding` | 解绑 |
| `GET /devices/{id}/shadow` | 设备影子（属性当前值） |
| `PUT /devices/{id}/properties` | 设置可写属性，`{volume: 60}` |
| `GET /devices/{id}/services` | 设备可调用的服务（物模型声明的与设备上报的合并，不含 `hidden`） |
| `POST /devices/{id}/services/{service_id}/invoke` | 调用服务，`{arguments}` → `{result}`；设备离线时返回 `device.offline` |
| `GET /devices/{id}/wake-word` · `PUT …/wake-word/sensitivity` | 唤醒词与灵敏度（主人改） |
| `PUT` · `DELETE /devices/{id}/wake-word/recording-consent` | 同意收集唤醒录音、撤回并删除（仅主人） |
| `PUT` · `DELETE /devices/{id}/wake-word/second-check-consent` | 同意、撤回二次确认（仅主人） |
| `GET /devices/{id}/firmware` | 当前版本、可升级版本与升级状态 |
| `POST /devices/{id}/firmware/upgrade` | `owner` 升级这一台设备，返回 202 |
| `GET /agents` | 模板角色和我自建的角色，`?scope=all\|template\|mine` |
| `POST /agents` · `GET /agents/{id}` · `PATCH /agents/{id}` · `DELETE /agents/{id}` | 自建角色的增删改查；模板只读 |
| `GET /voices` | 预置音色和我的复刻音色，`?language=`、`?kind=preset\|cloned` |
| `POST /voices/clone` | 上传一段录音复刻声音，返回 202 和训练中的音色 |
| `GET /voices/{id}` · `DELETE /voices/{id}` | 查询（轮询训练状态）；删除我的复刻音色 |
| `GET /members` · `POST /members` | 家庭成员列表；添加 |
| `PATCH /members/{id}` · `DELETE /members/{id}` | 修改、删除成员（删除时一并删除声纹） |
| `PUT /members/{id}/voiceprint` · `DELETE /members/{id}/voiceprint` | 上传三段录音并登记声纹；删除声纹 |
| `GET /devices/{id}/sessions` | 该设备的会话列表，新的在前 |
| `GET /sessions/{id}` | 一段会话的基本信息 |
| `GET /sessions/{id}/messages` | 会话内的消息（含认出的说话人） |
| `DELETE /sessions/{id}` | 删除一段会话记录 |

令牌对的形状：`{"access_token": "", "refresh_token": "", "expires_in": 900, "user": {...}}`。

### 按物模型检查

App 接口、管理接口和运维命令共用 `internal/device` 里的一套检查（`CheckPropertyWrite`、`CheckServiceArguments`）：

- 写属性：属性存在且可写；类型一致（布尔只接受 `true` / `false`，不接受 `0` / `1`）；不接受 `null` 和含 NUL 的字符串；数值按十进制精确比较范围和步长（步长从下限起算，没有下限从 0 起算），整数按整数形式保存；字符串至多 4 KiB，枚举须是选项之一；`json` 类型至多 16 KiB。
- 调用服务：参数是 JSON 对象，至多 16 KiB，按服务的 `input_schema` 校验，从不加载外部引用。没有 `input_schema` 的服务只接受空对象；`input_schema` 无法使用（例如引用了外部地址）时该服务不接受任何调用。

管理接口按**设备**的物模型检查（产品声明与设备上报合并），所以能调用设备上报的工具，包括 `hidden` 和 `user_only` 的：`hidden` 只对最终用户隐藏。

运维命令 `device write` 对没有声明任何属性的产品不做检查，交给协议适配器。

### 给已有产品补品类默认值

品类默认值（能力、物模型）只在新建且没有给物模型的产品上抄入。已有产品用 `POST /products/{id}/apply-category-defaults`（`product.manage`）或 `aiiotd product set <key> --category-defaults` 补齐：加上缺少的能力、属性、服务（带标记），给同类型的已有属性补 `read`、`write`（`write` 只给 `rw`），产品里已经声明的内容不改；返回并记审计补了什么。规则在 `internal/product`。

### 接口语义

**状态码与错误**

- 错误体是 problem 文档，带稳定的 `code`（如 `device.offline`）、`request_id`，字段被拒时带 `errors[]`。每个操作可能返回的错误码列在契约的 `x-error-codes` 里。
- `401` 只表示“令牌不可用”。验证码错、密码错是 `422`，所以客户端对任何需要登录的接口遇到 `401` 都可以放心刷新令牌后重试。
- 调用者无权看到的资源一律 `404`，不用 `403`，不泄露是否存在。
- 激活码：不存在 `404`，已过期 `410`，设备已被别人绑定 `409`。用过而仍在有效期内的激活码，由绑定它且仍是 `owner` 的人再次提交时，返回 201 和原来的设备，什么都不改。

**账号**

- 手机号用 E.164 格式（`+8613800000000`）。
- 发送验证码返回 `{resend_after, expires_in}`，不透露该号码是否已注册；连续输错 5 次，当前验证码作废。
- 密码 8–64 位。
- 退出登录用请求体里的 refresh token 鉴权，access token 过期后也能退出；重复调用结果相同。
- 刷新令牌每次使用都轮换。刚被换掉的那个令牌在 30 秒内再次使用时照常签发新令牌对（客户端没收到上一次应答时会这样），超过 30 秒再出现则视为泄露，整族作废。
- 注销账号：见“存储层规则”的“注销账号”（声纹实现后一并删除，功能已关闭时也删）。
- `locale` 是短信和邮件用的语言：注册时取自 `Accept-Language`，用户在 App 里换语言时更新。`country` 可空。
- 手机号区号不在品牌允许范围内时，发验证码返回 `request.validation_failed`。

**设备**

- `PATCH`：字段缺省或为 `null` 表示不改；可选的文本字段传空串表示清空。
- 设置属性是部分更新，设备离线时也成功：值写进影子的 `desired`，设备上线后下发（排队 30 天，尚未送出的多次修改合并为一条），设备上报的值与期望值一致后从 `desired` 里消失；写不进去（被拒绝、失败、过期）时也消失，`reported` 不变。设备在线时接口至多等 2 秒结果再返回。任一值被物模型拒绝时整个请求不生效。
- 自建角色每个账号至多 20 个。角色的名称、简介、人设、开场白和成员称呼经内容审核（与语音链路相同的关键词表）。
- 设备拒绝或执行失败时返回 `device.service_failed`，`detail` 末尾括号里带设备给出的错误码。
- 调用服务最多等 10 秒，超时返回 `device.timeout`，离线返回 `device.offline`。
- 只有 `owner` 能改设备名称、换角色、改 `voice_lock`、升级固件、删除会话。
- `owner` 解绑会移除该设备的全部绑定并把设备重置为未激活，`voice_lock` 回到 `off`；`member` 解绑只移除自己的绑定。
- `owner` 解绑时这台设备的会话记录随之删除；会话记录只显示当前 `owner` 名下产生的（`ChatSession.user_id`）。
- 会话列表新的在前；会话内的消息旧的在前。

**可选功能关闭时**

- `features` 里没有某项功能，可能是品牌没开，也可能是服务端提供不了（如没有配置声纹服务）。
- 功能关闭后，新建和修改被拒绝（403）；用户已经存下的内容仍可读取和删除。

**录音上传**

- WAV、16 位 PCM、单声道、16–48 kHz。朗读文字随 App 内置，服务端不下发，也不核对读的内容。
- 复刻：一段，10–60 秒，至多 10 MB；声纹：三段，每段 2–10 秒、至多 2 MB。
- 授权同意随上传请求一起提交（`consent` 必须为真），服务端记录时间。

**声音复刻**

- 复刻音色只有本人可见，状态为 `training` / `ready` / `failed`；App 轮询查看，超过 24 小时未完成记为失败。`ready` 的音色带服务端生成的试听 `sample_url`（签名地址，一小时有效），没有单独的试听接口。
- `training` 和 `ready` 计入 `voice_clone_limit`，超限返回 `voice.limit_reached`（409）；平台暂时做不了（如厂商音色位用完）返回 `voice.clone_unavailable`（503）。
- 删除复刻音色后名额立即释放，用它的角色 `voice_id` 置空、改用默认声音，App 删除后重新读取角色。功能关闭期间角色保留 `voice_id`，用默认声音说话。

**家庭成员与声纹**

- 每个账号至多 10 个成员，称呼 1–16 字并过内容审核。
- 登记是同步的；失败时原有声纹不变。修改成员身份（大人 / 孩子）会删除其声纹，因为同意是按原身份给的。
- `voice_lock`：`soft` 下认不出的声音按客人对待（没有个人记忆、大人专属操作和设备控制）；`strict` 下不回应，内容也不保存。开启需要至少一位已录入的成员，否则返回 `device.voice_lock_requires_voiceprint`（409）。
- 账号下不再有可用声纹时（删声纹、删成员、改身份、换模型），服务端把该主人名下设备的 `voice_lock` 改回 `off`。声纹功能关闭期间读出来是 `off`。

**固件升级**

- 在线且空闲的设备立即收到重启指令（自研协议是升级消息），在对话中的等对话结束，离线设备下次启动时安装，期间状态为 `pending`。细则见 [firmware.md](firmware.md)。
- 协议不支持升级或设备挂在网关下返回 `firmware.unavailable`。
- 没有可升级版本返回 `firmware.nothing_to_upgrade`，已有升级在进行返回 `firmware.upgrade_in_progress`（均 409）。

**角色**

- `custom_agents` 关闭时，新建和修改角色返回 `agent.customization_disabled`（403）。
- 删除正在使用的自建角色会成功：使用它的设备回落到产品的默认角色（实现上先清引用再删，见“存储层规则”）。
- 模板的 `persona_prompt` 不返回给 App，它是厂商自己的内容。
- 自建角色：`persona_prompt` 1–2000 字，`greeting` 至多 200 字，`description` 至多 100 字。

**不返回给 App 的字段**

`tenant_id`、`client_id`、`ip`、`metadata`、厂商侧字段、`latency_ms`、`owner_user_id`、`llm_profile_id`、`audio_key`。消息的录音以签名地址 `audio_url` 给出，一小时有效，格式为 MP3、AAC 或 WAV，因此后端保存或下发前要把 Opus 录音转码。

### 账号与权限的实现规则

- access token 是签名令牌，按受众（App、后台）各自从配置的密钥派生签名密钥，与设备令牌互不通用；每个请求都重新读账号，停用立即生效。
- App 的 access token 在退出后仍有效到过期；后台的 access token 在退出、重置密码、停用账号后立即失效（请求时检查所属登录是否还在）。
- 密码用 argon2id，参数写在哈希里。后台账号密码 10–128 位。账号是否存在，登录的应答和耗时一样。
- 同一账号名 15 分钟内输错 10 次后暂停尝试（因此别人可以故意让某个账号暂时登不上）。按来源地址的限流在反向代理后面要配 `api.trusted_proxies`，否则所有客户端算作一个地址。
- 列表的 `cursor` 是加密的，只对发出它的列表、租户和过滤条件有效。
- 带 `Idempotency-Key` 时，请求还在处理中返回 503 `server.unavailable`（带 `Retry-After`），同一键换了请求体返回 409。

## 管理后台接口（`/api/admin/v1`）

唯一依据是 `api/openapi/admin-v1.yaml`。目前有：登录、刷新、退出；`/me` 与改密码；`/context`（角色、权限码、当前租户及其品牌、可用品类与开通方式）；租户的列表、创建、停用与恢复、能否使用平台服务（仅平台管理员）；后台账号的列表、创建、改角色与状态、重置密码；服务器目录（`/catalog`：品类、协议、能力）；产品；设备（列表、登记、改名、停用、挂到网关下）；设备的最新值与历史；下发指令（写属性、调用服务、查看与撤销）；告警与告警规则；设备分组；总览数字；审计日志；App 用户；对话记录；品牌配置；厂商凭据；角色模板与预置音色；用量；租户自定义品类（`/categories`）；分组树（`/group-tree`）；设备的重置、删除和批量导入；唤醒词、模型版本、唤醒统计、录音条数与导出；设备的实时消息流。

- 下发指令先落库再投递，每条至多发送一次；结果为 `applied`、`mismatch`、`queued`、`refused`、`unknown`、`expired`、`cancelled`，由指令的状态和 `error_code` 得出。超时与断线一律是 `unknown`，不报失败、不重发。链路未加密被拒绝是 `refused`，代码 `link_not_encrypted`，同样不重发。必须带 `Idempotency-Key`。发送前写审计，入库后再写一条带指令 id（失败则记为失败），两条用 `attempt` 关联。服务调用的参数值可能是密钥：审计只记参数名，指令历史里值一律显示为 `[redacted]`（库里的待发指令仍是原值，会话要靠它下发）。服务的 `input_schema` 只能引用自身和内置的 JSON Schema 草案，否则保存产品时拒绝。

- 平台管理员不属于任何租户，操作某个租户时每个请求带 `X-Tenant-Id` 指明；租户账号带这个头一律 403（`admin.tenant_header_not_allowed`），哪怕填的是自己的租户。
- 权限码与四个角色的对应表只在 `internal/iam/permission.go`。`viewer` 只读；`operator` 管产品、设备、分组、告警、固件、角色和 App 用户，并可向设备下发指令（`device.control`，与编辑分开）、查看设备的实时消息流（`device.debug`）；`tenant_admin` 另管账号、品牌和厂商配置，能查看审计日志，能按家长请求删除 App 用户（`app_user.erase`），能重置和删除设备（`device.reset`、`device.delete`，删掉的是主人的东西且不可恢复，所以不给 `operator`）；`platform_admin` 另管租户。
- 单独授予的权限：`conversation.read`（看对话记录）**不属于任何角色**，只有单独授予给某个账号才有，平台管理员也一样。授权存在 `AdminUser.grants`，可授予的代码是封闭集合，目前是它和 `wake_recording.export`（导出经同意收集的唤醒录音，同样不属于任何角色）。`tenant_admin` 给本租户账号（包括自己）授予和收回，`platform_admin` 给任何账号；走 `PATCH /accounts/{id}`。权限不写进访问令牌，每个请求读账号，授予和收回立即生效。每次授予和收回各写一条审计（`account.grant` / `account.revoke`：谁、给谁、哪个权限）。`/me`、登录应答和 `/context` 给出含授权在内的实际权限。
- 设备的实时消息流（`GET /devices/{id}/messages`，见 [device-messages.md](device-messages.md)）：需要 `device.debug`，有租户限制的账号只能看本租户设备，网关下挂的设备随网关看。对话原文另需 `conversation.read`，否则只给字数。开始和结束各写审计（`device.watch.start` / `device.watch.end`：谁、哪台、起止、是否含内容），含内容时另写一条 `conversation.read`。设备换主人或位置、被删除，账号退出、停用或失去权限时立即结束。内容不落库。设备列表的 `bound`（可过滤）与设备详情的 `claim_code`（状态与过期时间，不含码）同批加入。
- 租户管理员只能管理本租户的 `operator` 和 `viewer`；平台管理员还能管理租户管理员和平台账号。没有人能改自己的角色、状态或用管理接口重置自己的密码；最后一个可用的平台管理员不能被停用。

- 租户自定义品类：标识（与内置品类不重复，至多 32 字符）、各语言名称、图标名、颜色，每个租户至多 100 个。没有默认值：这种品类的产品必须指定协议，不带能力和物模型，“补品类默认值”什么也不加。有产品使用时不能删除。目录和 `/context` 与内置品类一起列出（`custom: true`）。命令行的 `product create` 也接受。
- 目录里每个协议的传输方式、能否带下挂设备、配置种类，由适配器的可选接口 `protocol.Describer` 给出。
- 设备列表另可按告警状态（`alarm`）、是否应答（`answering`：网关在线时，下挂设备在线为真；已启用、曾经出现过而现在离线为假）、是否分组过滤，`group_id` 加 `include_subgroups=true` 包含下级分组；网关行给出 `child_count` 与 `children_online`。告警与告警规则可按品类过滤。
- `/group-tree`：全部分组按名称分页，带直接设备数和整棵子树的设备数、在线数、告警设备数，全部在数据库里分组计数。
- `/context` 的 `may_set_vendor_address` 表示本账号能否设置厂商服务地址（见下）。
- 总览：设备总数、已激活（`activated_at` 非空）、在线、最近 7 天新增，以及按级别统计的未结束告警；按租户、品类、产品给出，全部在数据库里分组计数，不含任何品类特有的指标。产品列表只给按名称的前 100 个，`products_total` 是总数，各项合计仍包括全部。
- 审计日志只读一个租户的；平台管理员必须带 `X-Tenant-Id`。没有租户的平台级记录目前没有接口可读。App 用户的来源地址，租户账号只看到网段（IPv4 `/24`，IPv6 `/48`），平台管理员看到完整地址。
- App 用户：手机号只显示末 4 位（不足 8 个字符显示末 2 位），邮箱显示首字符和域名（`@` 前只有 1、2 个字符时一个都不显示）；可按完整手机号或完整邮箱精确查找（`POST /app-users/lookup`，值放在请求体里，避免联系方式进入代理和访问日志；不写审计、不进日志），部分值查不到任何人；已注销的账号不出现。
- 停用 App 用户（`disabled_at` 记开始时间）**做什么**：家长不能登录，访问令牌立即失效；停用和启用都作废全部刷新令牌（启用后要重新登录），停用期间不会建立新会话。**不做什么**：不解绑设备，玩具照常对话，数据保留——**唯一例外是唤醒词**：停用在同一事务里删除经同意收集的唤醒录音，并结束录音和二次确认两项同意。**这一步不可撤销**，重新启用不会恢复录音，家长要重新同意。停用期间不保存对话文字和录音：语音能力在写入对话的同一事务里核对主人账号（`iam.UserDisabled`），停用时直接丢弃，不算错误；停用期间丢过内容的会话，之后也不再写摘要。用量照常记录。重新启用后，新的对话照常保存，停用期间的内容不会补记。
- 按请求删除 App 用户：`POST /app-users/{user_id}/erase`，需要 `app_user.erase`、`Idempotency-Key`，并在请求体里重填用户 id。与 App 里“注销账号”是同一段删除代码（`internal/account`），停用中的账号也可删除。审计记操作人和用户 id、注明应用户请求，不含联系方式。
- 对话记录：必须指定设备或用户；只显示当前 `owner` 名下的会话，解绑、易主和没有主人时的记录一概不显示。不返回摘要和录音，工具返回的文本置空，超过 4000 字符的消息截断并标 `truncated`。需要单独授予的 `conversation.read`。每次读取消息写一条审计 `conversation.read`（会话与读者），写不进审计就不返回内容。
- 品牌：激活播报语及其各语言版本和角色模板一样经内容审核。可改名称、颜色、链接（仅 `https`）、激活播报语、语言、地区、区号、登录方式、协议版本和功能开关（`blufi`、`custom_agents`、`voice_clone`、`voiceprint`）。`logo_url`、`custom_domain`、`app_key` 只读：图片存储按 App 用户归属，不适合放品牌标志。
- 厂商凭据：密钥只进不出，按行加密（`cmd/aiiotd` 注入语音能力的加密函数）；`config` 只返回字段名，不返回值；存有密钥时改 `config` 必须同时重填密钥（`config` 决定密钥发往哪里）；名字像密钥的 `config` 字段（任意层级）被拒绝；删除时引用它的角色改用默认配置。创建和修改时按运维命令同样的方式检查凭据（打开提供方，不连厂商），不通过则按字段拒绝。表单由提供方在注册处的自述（`internal/infra/service`）生成，控制台不认识任何厂商。连通性测试（`POST /provider-credentials/test`，平台级在 `/platform/…`）做一次最小的真实调用，经 `internal/infra/egress`，限流并审计；测已保存的值才记状态；对键入的设置测试时必须同时给出密钥。厂商返回的文字经清洗、限长，去掉密钥片段。`POST /services/try` 让一句话依次经过识别、大模型、合成，不落对话记录，用量照记。见 [services.md](services.md)。
- 厂商服务地址：`config.base_url`、`config.endpoint`（按提供方解码方式匹配，不分大小写）决定服务器连到哪里。谁能设置取决于服务器配置 `voice.allow_private_vendor_addresses`：默认关闭，服务器在拨号时拒绝非公网地址，有 `credential.manage` 的账号（租户管理员也是）都能设置；打开后只有平台管理员能设置或修改，租户管理员发送会得到 `set_by_platform`，修改其他设置时已设的地址原样保留且看不到。能设置地址的人发送 `config` 是整体替换，不带地址即删除。填的地址必须是完整的 `https`（`endpoint` 为 `wss`）URL，明文 `http`/`ws` 只允许本机回环，不带用户信息、片段或空的 `?`。演示版允许私有地址，按打开处理。
- 角色模板：只管理没有归属的角色，文本经内容审核，只能选启用的预置音色，头像只接受 `https` 地址。
- 用量：按租户时区的自然日汇总，返回“种类 + 数量”；用量表目前只有语音的四列，其他品类的用量还记不进去。

### 尚未提供、已定去向的能力

| 能力 | 去向 |
|---|---|
| 邮箱验证与找回密码 | M4 与短信一样做成可插拔的发信接口：注册和重置都凭发到邮箱的验证码。在此之前邮箱注册不校验邮箱归属，只用于联调 |
| 多个账号共享一台设备 | 不在首期；绑定的 `member` 角色保留在模型里，暂无创建入口。注意它和声纹用的“家庭成员档案”是两回事 |
| 监护人同意记录 | 已决定不做：绑定后即可对话，不保存同意记录 |

## 与小智协议的对应

- 开通方式为 `activation_code` 时，设备首次出现时创建 `Device`（`status: inactive`），同时签发 `ActivationCode`，设备播报 6 位激活码。
- 用户在 App 里输入激活码 → `POST /devices/bind` → 设备变为 `active`，生成 `owner` 绑定，设备侧的激活轮询随即返回 200。
- 设备上报的 MCP 工具存在该设备的 `DeviceManifest`，不改产品；App 调用服务时，后端向设备发 `tools/call`。
- WebSocket 模式下设备只在对话时连接，`online` 在此模式下表示“近期有过对话或签到”；MQTT 模式下才是真正的长连接在线。
