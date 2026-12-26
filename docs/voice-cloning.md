# 声音复刻

家长在 App 里朗读 10–60 秒，语音厂商据此生成一个音色，家长自己的角色用它说话。接口见 `api/openapi/app-v1.yaml` 的 `/voices*`。

## 流程

1. 品牌开 `voice_clone`（控制台“品牌配置”，每人上限 `voice_clone_limit` 默认 3），服务端有支持复刻的合成配置（租户自己的优先，否则用平台的）。两者都满足，`GET /brand` 的 `features` 才带 `voice_clone`。
2. `POST /voices/clone`：检查开关、名称、语言、同意项和录音（单声道 16 位 WAV、16–48 kHz、10–60 秒、不超过 10 MB、要有停顿且底噪不能太高），记下同意时间，占一个名额和一个音色位，返回 202。同一个 `Idempotency-Key` 24 小时内只生成一个音色。每个账号每天最多 10 次。
3. worker 节点按租约接手：提交录音、轮询状态；重启或换节点后接着做；超过 24 小时记失败。
4. 训练好后用固定的中性句子（按语言）合成一段试听，删除录音，状态变为 `ready`。App 通过 `sample_url`（签名地址）试听。
5. 角色选用后，只在音色主人名下的玩具、主人自己的角色上使用。

以下情况改用默认音色，玩具不会不出声：音色已删、未就绪、租户下没有任何品牌开着该功能、做出它的那套配置不再适用、厂商报错，或 3 秒内没有首包。失败过的音色在本节点 10 分钟内不再尝试。指标 `aiiot_voice_cloned_voice_fallbacks_total`（只带原因）；对话中每轮不多发任何请求。

## 存什么、存多久

| 数据 | 保存 |
| --- | --- |
| 录音 | 对象存储；`ready`、`failed` 或删除时立即删，最长 7 天（`voice.clone_recording_retention`） |
| 试听音频 | 对象存储；随音色删除 |
| 音色记录 | 数据库，含名称、语言、状态、同意时间、厂商侧编号 |
| 审计 | `voice.clone`、`voice.delete`，不含内容 |

删除音色或注销账号：记录、录音、试听立即删除，名额立即释放。厂商侧的删除在后台重试直到成功，成功前音色位不再分给别人，之后再隔两倍 `voice.settings_max_age` 才复用。管理员没有任何接口能听到家长的录音或试听。

## 接豆包（火山引擎“声音复刻”）

1. 控制台开通声音复刻并购买音色位，记下每个音色 ID（`S_` 开头）。
2. 控制台“服务配置”里添加豆包语音合成（API Key，旧版控制台另填 App ID）。
3. 在该配置下点“音色位”，每行填一个音色 ID。页面显示总数、占用、空闲。

复刻音色用单独的合成资源 `seed-icl-2.0`（设置项 `clone_resource_id`），预置音色仍用原资源，同一段对话里两种都能用。复刻接口地址 `clone_url` 一般不填。支持的语言见 `internal/capability/voice/tts/doubao/clone.go`。

文档来源（2026-12-27 经摘要工具读取，签约前请回原文核对）：

- 训练：<https://docs.volcengine.com/docs/doubao-voice/tone-training-http>
- 查询：<https://docs.volcengine.com/docs/doubao-voice/tone-query-http>
- 错误码与资源：<https://docs.volcengine.com/docs/doubao-voice/sound-replica-api-v3?lang=zh>
- 音色位购买与限制：<https://docs.volcengine.com/docs/doubao-voice/sound-replication-ord-erin-gand-usage-guide?lang=zh>
- 合成：<https://docs.volcengine.com/docs/doubao-voice/websocket-bidirectional-streaming-v3>

**删除在厂商侧做不到**：公开文档没有删除音色的接口。平台删除自己的数据并释放音色位，厂商音色位里的声音要到下次训练覆盖时才消失。

## 费用

- 音色位按个购买；预付费音色位最多训练 15 次，用完后只能空着（页面上单列）。
- 复刻音色的合成按复刻资源单独计费；试听每个音色合成一句。
- 文档称“启用”过的音色不能再训练，且长期不用的试用音色会被删除。

## 未核实

全部内容都没有对真实厂商验证过（只对本地替身）：旧版控制台的鉴权在复刻接口上是否可用；重训后查询状态是否可能短暂给出旧声音；合成试听是否算“启用”音色位（若算，音色位就无法复用）；预付费音色的 7 天自动删除；控制台里能否人工删除。

## 待定问题

- 接口约定写“厂商持有的声音会被删除”，App 的说明也如此；豆包做不到，需要向厂商确认删除办法，或改约定与同意文案。
- 用户属于租户而不属于某个品牌，所以“功能关闭”按“租户下所有品牌都关了”判断。
- 只支持预付费音色位；后付费自定义音色 ID 未做。
