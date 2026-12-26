# 告警推送

告警产生时推到手机上。国内与海外都做，通道可插拔：`apns`（iPhone）、`fcm`（海外 Android）、`jpush`（国内 Android，聚合推送）。

## 规则

- **谁收**：只推给此刻按 `device.Access` 有访问权的账号，且告警是在其访问期间产生的。首次推送给设备主人；严重告警过 15 分钟仍在发生、无人确认，再推一次，给主人和其他有访问权的成员。
- **不推**：发送前告警已恢复或已确认（每一条推送发出前重新核对账号、偏好、静音、访问权，每台手机发出前核对归属和登录状态）、设备已换手、账号停用或注销、手机已退出登录、用户关闭了推送或静音了这台设备、低于所选级别。告警恢复本身不推送。
- **免打扰**：默认 22:00–08:00。严重告警任何时候都推；其余在免打扰时段内的，结束后汇总一次，只含仍在发生且未确认的。
- **防刷屏**：同一规则、设备、属性对同一人 30 分钟内最多推一次（窗口内重新触发的不丢弃，到窗口结束时仍在发生才推）；同一网关短时间内的多条合并成一条带数量；每人每小时最多 10 条，超出的合并后延后发。严重告警不受每小时上限限制。
- **内容**：只有级别和设备名称（合并时是数量），不带数值和位置；点开 App 再看。
- **二次提醒替代首次**：同一告警的二次提醒到期或已发出时，还没发出的首次推送不再发。
- **严重告警不排队**：单独一路处理（每秒一次），不等普通告警；合并等待至多 2 秒。
- **退出登录**：手机在离线时退出登录，服务端收不到，在该登录会话结束或手机重新联网退出之前仍可能收到推送。
- 短信和电话只预留接口；固件提醒只预留接口（`push.Reminder`），不发送。

## 通道与凭据

在后台“服务配置 → 推送”里配置，平台与租户两级，规则同其他服务（见 [services.md](services.md)）。一个通道一条配置，可以同时启用多条。“连接测试”向填写的令牌发一条测试通知。

| 通道 | 页面上的项 | 官方文档（2026-12-26 读取） |
| --- | --- | --- |
| `apns` | 团队 ID、密钥 ID、Bundle ID、环境、`.p8` 文件内容 | Apple：Sending notification requests to APNs、Establishing a token-based connection to APNs、Handling notification responses from APNs |
| `fcm` | 服务账号 JSON 文件内容 | Firebase：FCM HTTP v1、ErrorCode；Google：OAuth 2.0 for server to server applications |
| `jpush` | AppKey、Master Secret | 极光：推送 API v3、服务端概述（鉴权、频率限制） |

**三个通道都只对着本地假服务器测过，没有用真实账号发过。**

国内聚合推送选极光（JPush）：REST v3 一次请求即可发送，Basic 认证不需要另换令牌，请求、成功响应、错误码和限流响应头都有公开文档，注册 ID 失效有明确的错误码（1011）。个推要先换取鉴权令牌，所读页面没有说明失效 CID 的返回；友盟的签名算法和错误码在另外的附录里，所读页面同样没有说明无效设备令牌。极光要送达国内手机，还需在其控制台配置各手机厂商通道。

## 实现

- 触发告警的事务里只写一行待发事件（`push_events`），不查收件人。worker 每 `push.interval` 一次（严重告警每秒一次），把事件展开为“每人每阶段一条”（`push_deliveries`，唯一约束保证不重复），再按人发送：`push_queues` 上的租约保证同一人同时只有一个 worker 在发。
- 暂时性失败按 1、2、4 分钟……退避（至多 1 小时，或按通道要求的时间），`push.max_attempts` 次后放弃。严重告警不受次数限制：只要告警仍在发生、无人确认且未超过 `push.max_age`，就一直重试，间隔至多 5 分钟（APNs 对 5xx 的说法是“15 分钟后可以重试”，不是强制要求，严重告警按 5 分钟）。推送通道因数据库或密钥读取出错而打不开，按暂时性失败处理。
- 只有通道明确表示“这个安装已经不在”才删除手机：APNs 的 `410`、FCM 的 `UNREGISTERED`。APNs 的 `BadDeviceToken`、`DeviceTokenNotForTopic` 多半是环境或 Bundle ID 配错，只记为失败，并在连接测试结果里提示。极光的 1011 在错误码说明里也包括“注册 ID 不属于当前 AppKey”，因此不删除手机；失效的手机靠登录会话过期和每人数量上限清理。
- 与其他 worker 冲突（死锁、串行化失败、唯一约束、库忙）立即带少量随机间隔重试；严重告警的事件失败后按 5 秒、15 秒、1 分钟、之后 5 分钟重试。App 每次启动的重新登记只原地更新本机记录，已收到的手机不会再收一次；发送时令牌恰好更换的，几秒后重试；worker 正常停止时仍记下已发出的结果。
- 事件因数据库出错不会被放弃。严重告警的推送最终放弃时（通道拒绝、未配置、超过 `max_age`）记日志并计入 `aiiot_push_critical_dropped_total{reason}`。
- 每一路按租户轮流取；每一路同时服务至多 16 个账号，单个租户至多 8 个。单次发送限时 10 秒，同一账号的多台手机并行发；一轮超过 30 秒的账号，剩下的下一轮再发。
- worker 在发出之后、记录之前崩溃时，这一条会再发一次（APNs 用同一个 collapse id 覆盖）。
- 超过 `push.max_age`（24 小时）的告警不再推；记录保留 `push.retention`（30 天）。参数见配置文件的 `push` 段。
- 指标 `aiiot_push_messages_total{channel,result}`。演示版另有写文件的假通道（数据目录下 `dev-push.jsonl`），配成推送服务后代替未配置的通道。
- 后台告警列表给出每条告警推给了几人、失败几人、等待几人，不给名单。

## App 接口（`/api/app/v1`，以 `api/openapi/app-v1.yaml` 为准）

都要 `X-App-Key` 和登录。任何响应都不返回推送令牌。

### 手机

`PUT /me/push/phones/{installation_id}`：登记或更新本机。每次启动、登录后、令牌或语言或时区变化时调用。

- `installation_id`：App 首次安装时随机生成并保存，8–64 位 `A-Za-z0-9._-`。
- 请求体（都必填）：

```json
{"platform": "ios", "channel": "apns", "token": "…", "locale": "zh-CN", "timezone": "Asia/Shanghai"}
```

`platform`：`ios` | `android`。`channel`：`apns`（只能配 `ios`）、`fcm`、`jpush`。`token`：1–4096 字符（极光填 Registration ID）。`locale`：BCP 47。`timezone`：IANA 名。

- `200`：`{"installation_id","platform","channel","locale","timezone","last_seen_at"}`。
- `422 request.validation_failed`。
- 同一令牌或同一 `installation_id` 换账号登记时，归新账号。每个账号最多 10 台，超出时去掉最久没出现的。

`DELETE /me/push/phones/{installation_id}`：`204`（本来没有也是 204）。退出登录、会话结束、账号停用或注销时服务端也会删除，App 退出时不必单独调用。

### 偏好

`GET /me/push/preferences` → `200`：

```json
{"enabled": true, "min_severity": "info",
 "quiet_hours": {"enabled": true, "start": "22:00", "end": "08:00"},
 "timezone": null,
 "muted_device_ids": []}
```

- `min_severity`：`info` | `warning` | `critical`。
- `quiet_hours.start` / `end`：`HH:MM`，可跨午夜；两者相同表示没有免打扰时段。
- `timezone`：`null` 表示跟随最近出现的手机。

`PATCH /me/push/preferences`：只传要改的字段（`enabled`、`min_severity`、`quiet_hours.{enabled,start,end}`、`timezone`；`timezone` 传 `""` 表示改回跟随手机）。返回同 `GET`。错误 `422`。

### 静音单台设备

`PUT /devices/{device_id}/push-mute` 静音、`DELETE` 取消，都返回 `204`；主人和成员都可以，各管各的。无权访问 `404 device.not_found`。解绑后重新绑定不保留静音。网关和下挂设备分别静音（静音网关不影响下挂设备）。

### 推送消息

标题和正文由服务端按手机语言（中、英）给出。附带数据（字符串键值）：

| 键 | 值 |
|---|---|
| `kind` | `alarm` 单条；`alarm_repeat` 仍未确认；`alarm_group` 同一网关合并；`alarm_summary` 免打扰后汇总 |
| `alarm_id` | `alarm`、`alarm_repeat` 有；合并时是其中一条最严重的；汇总没有 |
| `device_id` | 设备；合并时是网关；汇总没有 |

点开后：有 `device_id` 打开该设备的告警（`GET /devices/{id}/alarms`），否则打开告警列表（`GET /alarms`）。
