# 领域模型与接口约定

后端存储层、管理后台和 App 共同遵守的契约。要改实体或接口约定，先改这里，再改代码。

## 通用约定

- **标识**：所有主键是 UUIDv7 字符串。
- **时间**：RFC 3339，UTC，例如 `2026-12-25T06:30:00Z`。
- **JSON 字段**：snake_case。可空字段省略或为 `null`，客户端两种都要能处理。
- **路径前缀**：App 用 `/api/app/v1`，管理后台用 `/api/admin/v1`。
- **分页**：`?limit=`（默认 20，最大 100）和 `?cursor=`；响应为 `{"items": [...], "next_cursor": ""}`，空串表示没有下一页。
- **错误**：RFC 9457 的 `application/problem+json`，含 `type`、`title`、`status`、`detail`，另加稳定的 `code`（如 `auth.invalid_code`、`device.activation_code_expired`）。客户端按 `code` 分支和本地化，不解析 `detail`。
- **鉴权**：`Authorization: Bearer <access_token>`。access token 有效 15 分钟；refresh token 有效 30 天，每次刷新轮换，旧的立即作废。
- **品牌识别**：App 的每个请求带 `X-App-Key`，由它确定租户和品牌；登录后令牌里也带租户，两者不一致时拒绝。
- **语言**：`Accept-Language`，后端据此返回本地化的提示文案。
- **幂等**：创建类请求可带 `Idempotency-Key`，相同键在 24 小时内返回同一结果。

## 实体

所有业务实体都带 `tenant_id`、`created_at`、`updated_at`，下面不再重复列出。

### Tenant 租户
`id`、`name`、`slug`（唯一）、`status`（`active` / `suspended`）。

### Brand 品牌（OEM 配置，一个租户可有多个）
`id`、`app_key`（唯一，App 构建时写入）、`name`、`logo_url`、`primary_color`、`secondary_color`（`#RRGGBB`）、`dark_mode`（`system` / `light` / `dark`）、`activation_message`（设备播报激活码时的提示文案）、`support_url`、`privacy_url`、`terms_url`、`custom_domain`、`features`（字符串数组，开关可选功能，如 `sms_login`、`email_login`、`blufi`）。

### AdminUser 后台账号
`id`、`tenant_id`（平台级账号为空）、`username`、`email`、`password_hash`、`role`（`platform_admin` / `tenant_admin` / `operator` / `viewer`）、`status`（`active` / `disabled`）、`last_login_at`。

### EndUser App 用户
`id`、`phone`、`email`（两者至少一个，租户内唯一）、`password_hash`、`nickname`、`avatar_url`、`status`（`active` / `disabled` / `deleted`）、`last_login_at`。

### Product 产品
`id`、`key`（全局唯一，出现在设备的 OTA 地址里）、`name`、`category`（`ai_toy` / `generic`，以后扩展）、`protocol`（`xiaozhi` / `mqtt-thing`）、`capabilities`（`voice`、`ota`、`mcp`、`telemetry` 的子集）、`thing_model`（见下）、`board_types`（字符串数组，匹配小智固件上报的板型）、`default_agent_id`、`status`（`active` / `disabled`）。

`thing_model` 的结构：
```json
{
  "properties": [{"id": "volume", "name": "音量", "type": "int", "min": 0, "max": 100, "unit": "%", "access": "rw"}],
  "events":     [{"id": "low_battery", "name": "电量低", "params": []}],
  "services":   [{"id": "self.audio_speaker.set_volume", "name": "设置音量", "source": "mcp",
                  "input_schema": {"type": "object", "properties": {"volume": {"type": "integer"}}}}]
}
```
`type` 取 `bool`、`int`、`float`、`string`、`enum`、`json`；`access` 取 `r`、`rw`。`source` 为 `mcp` 的服务由设备上报的 MCP 工具自动生成。

### Device 设备
`id`、`product_id`、`device_key`（小智设备为小写、冒号分隔的 MAC；产品内唯一）、`client_id`、`serial_number`、`name`、`status`（`inactive` 未激活 / `active` / `disabled`）、`online`（只读，由在线状态推导）、`last_seen_at`、`firmware_version`、`board_type`、`ip`、`activated_at`、`agent_id`（当前使用的角色）、`metadata`（JSON）。

### DeviceBinding 设备绑定
`id`、`device_id`、`user_id`、`role`（`owner` / `member`）。一台设备只有一个 `owner`。

### ActivationCode 激活码
`code`（6 位数字）、`device_id`、`challenge`、`expires_at`（签发后 10 分钟）、`used_at`、`used_by`。

### DeviceShadow 设备影子
`device_id`、`reported`（JSON）、`desired`（JSON）、`version`（每次变更加一）。

### Agent 角色（智能体）
`id`、`owner_user_id`（为空表示租户提供的模板，非空表示用户自建）、`name`、`avatar_url`、`description`、`persona_prompt`（人设）、`greeting`（开场白）、`language`（如 `zh-CN`）、`voice_id`、`llm_profile_id`、`memory_enabled`、`is_template`。

### Voice 音色
`id`、`provider`、`provider_voice_id`、`name`、`gender`（`female` / `male` / `child` / `neutral`）、`language`、`sample_url`、`tags`、`enabled`。

### ProviderCredential 厂商配置
`id`、`kind`（`asr` / `llm` / `tts`）、`provider`（`doubao`、`anthropic`、`openai_compat` 等）、`name`、`config`（JSON：地址、模型名等非敏感项）、`secret`（密文，接口永不返回）、`enabled`、`is_default`。

### ChatSession 会话
`id`、`device_id`、`agent_id`、`user_id`（会话发生时的设备主人）、`started_at`、`ended_at`、`turn_count`、`summary`。

### ChatMessage 消息
`id`、`session_id`、`role`（`user` / `assistant` / `tool`）、`text`、`audio_key`（对象存储键，可空）、`emotion`、`tool_name`、`latency_ms`（JSON：各环节耗时）、`created_at`。

### Firmware 固件
`id`、`product_id`、`version`（点分整数，如 `2.6.1`）、`board_type`、`blob_key`、`size`、`sha256`、`release_notes`、`force`、`status`（`draft` / `released` / `withdrawn`）。

### OTACampaign 升级任务 / OTARecord 升级记录
任务：`id`、`firmware_id`、`target`（`all` / `percent` / `devices`）、`percent`、`device_ids`、`status`（`draft` / `running` / `paused` / `done`）。
记录：`id`、`campaign_id`、`device_id`、`from_version`、`to_version`、`status`（`pending` / `downloading` / `succeeded` / `failed`）、`error`。

### UsageRecord 用量
按租户、设备、自然日聚合：`day`、`device_id`、`asr_seconds`、`tts_chars`、`llm_input_tokens`、`llm_output_tokens`。

### AuditLog 审计
`id`、`actor_type`（`admin` / `user` / `system`）、`actor_id`、`action`、`target_type`、`target_id`、`detail`（JSON）、`ip`。

## 存储层规则

表结构在 `internal/infra/store/schema`，下面是落地时定下、上面各实体没有写明的规则。

**补充的表和字段**

- `RefreshToken`（App 用户）与 `AdminRefreshToken`（后台账号）：`token_hash`、`family_id`、`expires_at`、`revoked_at`、`ip`、`user_agent`。只存哈希；同一 `family_id` 内旧令牌被重用时整族作废。
- `Device.connection_id`：设备连上时写入本次连接的标识并置 `online`；断开时只有标识仍相同才清 `online`，迟到的断开事件因此无害。`last_seen_at` 每隔几分钟刷新一次（不是每包），长时间没刷新的设备由后台任务判为离线。在线设备的列表和计数都查数据库。
- `Product.is_default`：每个租户至多一个，用于按域名到达、不带产品标识的设备。

**唯一性**

| 范围 | 字段 |
|---|---|
| 全局 | 租户 `slug`、产品 `key`（不可改）、品牌 `app_key` 与 `custom_domain`、后台账号 `username` 与 `email` |
| 租户内 | 用户手机号、用户邮箱、音色 `(provider, provider_voice_id)`、厂商配置 `(kind, name)`、每种 `kind` 至多一个默认配置 |
| 产品内 | `device_key`、固件 `(board_type, version)` |
| 设备内 | 一个 `owner`、一个影子、一个未使用的激活码 |
| 成对 | 每个用户与设备一条绑定、每个升级任务与设备一条记录、每个租户每天每设备一条用量 |

激活码在租户的未使用激活码里唯一；过期未用的码仍占着号，签发新码前要先删掉。

**空值与取值**

- 文本列一律非空，默认空串；只有“没有”本身有含义时才允许为空（无归属、从未上线、尚未使用）。
- `tenant_id` 只在平台级后台账号、它们的令牌和平台级审计记录上为空；`platform_admin` 角色必须没有租户。
- 邮箱、用户名、`slug`、域名必须已经是小写且去掉首尾空白，否则拒绝，不做自动转换。
- 角色模板（`owner_user_id` 为空）与用户自建角色互斥。App 用户必须有手机号或邮箱；注销后保留这一行并清空两者，同一手机号可以重新注册。
- `UsageRecord.day` 是 `YYYY-MM-DD` 文本。`thing_model` 和影子里的值按原始 JSON 保存，大整数不丢精度。

**删除**

- 删设备会连带删除它的绑定、激活码、影子、会话、消息和升级记录；用量保留。
- 还有设备或固件的产品不能删。
- 被引用的角色不能直接删：先在同一事务里清掉设备的 `agent_id`、产品的 `default_agent_id` 和会话的 `agent_id`，再删。

**不进数据库的**

- 短信验证码、`Idempotency-Key` 的结果、限流计数：放键值存储，带过期时间。
- 音色按租户保存；平台内置的音色目录在创建租户时复制一份进去。

**租户隔离**

- 请求、消息或设备会话进入进程时，用 `tenancy.WithTenant` 绑定一次租户，然后把 `ctx` 一路传下去。没有绑定也没有声明越权的 `ctx`，任何读写都会报错。
- 确实要跨租户的地方（设备首次按产品 `key` 查归属、登录前按 `app_key` 查品牌、后台账号登录、平台管理员、后台任务）用 `tenancy.Bypass(ctx, 原因)`，原因只能在 `tenancy` 包里登记。
- 租户表之间的外键在数据库里是 `(tenant_id, x_id)` 复合键，即使越权写入也无法指向别的租户的行。
- 不写原生 SQL，不用 ent 的 upsert（按全局唯一键冲突时可能改到别的租户的行）；计数类更新用“先更新，没有则创建，冲突再重试”。

## App 接口清单（`/api/app/v1`）

| 方法与路径 | 说明 |
|---|---|
| `GET /brand` | 按 `X-App-Key` 取品牌配置，无需登录 |
| `POST /auth/sms/send` | 发送登录验证码，`{phone}` |
| `POST /auth/sms/login` | 验证码登录，未注册则自动注册，`{phone, code}` → 令牌对 |
| `POST /auth/email/register` | 邮箱注册，`{email, password, nickname}` |
| `POST /auth/email/login` | 邮箱密码登录 |
| `POST /auth/refresh` | 用 refresh token 换新令牌对 |
| `POST /auth/logout` | 作废当前 refresh token |
| `GET /me` · `PATCH /me` | 读取、修改昵称与头像 |
| `DELETE /me` | 注销账号（应用商店要求），解绑名下设备 |
| `GET /devices` | 我绑定的设备 |
| `POST /devices/bind` | 用激活码绑定，`{activation_code, name?}` |
| `GET /devices/{id}` · `PATCH /devices/{id}` | 详情；修改名称、当前角色 |
| `DELETE /devices/{id}/binding` | 解绑 |
| `GET /devices/{id}/shadow` | 设备影子（属性当前值） |
| `PUT /devices/{id}/properties` | 设置可写属性，`{volume: 60}` |
| `GET /devices/{id}/services` | 设备可调用的服务（来自物模型） |
| `POST /devices/{id}/services/{service_id}/invoke` | 调用服务，`{arguments}` → `{result}`；设备离线时返回 `device.offline` |
| `GET /devices/{id}/firmware` | 当前版本与可升级版本 |
| `GET /agents` | 模板角色和我自建的角色 |
| `POST /agents` · `GET /agents/{id}` · `PATCH /agents/{id}` · `DELETE /agents/{id}` | 自建角色的增删改查；模板只读 |
| `GET /voices` | 可选音色 |
| `GET /devices/{id}/sessions` | 该设备的会话列表，新的在前 |
| `GET /sessions/{id}/messages` | 会话内的消息 |
| `DELETE /sessions/{id}` | 删除一段会话记录 |

令牌对的形状：`{"access_token": "", "refresh_token": "", "expires_in": 900, "user": {...}}`。

## 与小智协议的对应

- 设备首次出现时创建 `Device`（`status: inactive`），同时签发 `ActivationCode`，设备播报 6 位激活码。
- 用户在 App 里输入激活码 → `POST /devices/bind` → 设备变为 `active`，生成 `owner` 绑定，设备侧的激活轮询随即返回 200。
- 设备上报的 MCP 工具写入产品物模型的 `services`；App 调用服务时，后端向设备发 `tools/call`。
- WebSocket 模式下设备只在对话时连接，`online` 在此模式下表示“近期有过对话或签到”；MQTT 模式下才是真正的长连接在线。
