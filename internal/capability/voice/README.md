# voice：语音对话能力

设备连上来，孩子说话，玩具用声音回答，随时可以打断。能力名是 `voice`，写进产品的 `capabilities` 即可启用。

## 文件

| 文件 | 内容 |
| --- | --- |
| `voice.go` | 注册、`Deps`、扩展点 `Extend`、`Tools` 接口 |
| `conversation.go` | 状态机：设备消息、定时器、打断 |
| `listen.go` | 一段话：识别与断句 |
| `turn.go` | 一次回答：执行、结算、说话人、预开的合成会话 |
| `tools.go` | 把会话里设备的服务提供给模型（默认的 `Tools`） |
| `model.go` | 提示词、模型流、工具循环、逐句审核、摘要 |
| `speculate.go` | 提前回答、确认说完、接着说算同一个问题 |
| `output.go` | 合成、编码、按实时节奏下发 |
| `settings.go` / `archive.go` / `recorder.go` | 读配置 / 写聊天与用量 / 后台写入队列 |
| `history.go` | 配置的后台刷新、模型的记忆 |
| `phrases.go` | 平台自己说的话（zh-CN、en-US）及其录音缓存 |

子包：`asr`、`llm`、`tts`（厂商接口与实现）、`text`（断句、清洗、表情）、`vad`、`moderation`、`speaker`（声纹，API 可单独引用）、`credential`（密钥封装）。

## 状态机

每个连接一个循环协程，独占全部状态。慢的工作都在别的协程里做，做完用 `post` 交回一个函数；循环从不等待网络、数据库或厂商。

```text
空闲 ──MediaOpen 上行──▶ 聆听 ──断句──▶ 思考 ──第一帧──▶ 说话 ──放完──▶ 空闲
  ▲                      ▲ │ 没听到内容     │              │      （realtime 回到聆听）
  │                      └─┘               │              │
  └───────────────── abort / 新的 MediaOpen / 插话 ◀───────┘
```

- **auto**：开始播放时设备自己关麦，放完后重新发 `MediaOpen`。
- **manual**：只有松开按键（或达到最长时长）才断句，厂商断句和静音都不算。
- **realtime**：麦克风一直开着，回答期间同时在听下一段话，用来发现插话。

下发顺序固定为：用户文字 → `thinking` 表情 → 心情表情 → `MediaOpen` 下行 → 每句文字及其音频帧 → `MediaClose` 下行。被打断的回答只要开始播放过，也一定发 `MediaClose`，否则固件会停在说话状态。

### 断句

厂商给实时文字时，平台自己按停顿确认说完（`confirm_silence*`，看文字像不像说完了），并在停顿 `speculate_silence` 后提前准备回答、确认前什么都不放出，见 [docs/latency.md](../../../docs/latency.md)。此外先到者为准：

1. 厂商的断句事件（文字听起来没说完时不采纳）；
2. 松开按键；
3. 静音 `end_silence`（厂商不给中间结果时），或 `fallback_silence`（厂商有中间结果，优先让它判断）；
4. `fallback_silence` 内一帧都没来；
5. 文字在两倍 `fallback_silence` 内没有变化（环境噪声盖住了静音）；
6. `max_utterance`。

断句后最多等最终文字 `recognition_timeout`，超时就用最后一次中间结果。

### 打断

`output.stop()` 返回后，不会再有任何东西发往设备：发送与停止用同一把锁。随后取消模型流、合成、工具，并调用 `DiscardMedia`。历史里只记真正放出来的部分：已发送的帧减去仍在提前量里的和网关丢弃的，再按比例换算成文字。

realtime 下的插话要求识别出足够清楚的文字（两个汉字或一个短单词），且不是玩具自己正在说的话；厂商不给中间结果时，改为连续人声 800 毫秒。

## 时间

延迟从说完话的那一刻算起，写入聊天消息的 `latency_ms` 和指标 `aiiot_voice_stage_seconds`：

`end_of_utterance` → `transcript` →（`speaker`）→ `llm_first_text` → `tts_first_audio` → `first_frame`；`asr_first_partial` 从开始说话算起。

提前做的事：连接时就读配置；开始收音时预热模型连接；识别出第一个字就打开合成会话；说话满 1 秒就开始比对声纹；第一句在逗号处就可以送去合成。

- **提前量** `playout_lead`（默认 240 毫秒，不超过 8 帧，这是固件的缓冲上限）：越大越抗抖动，打断后多放的也越多。
- **缓冲**：待播音频加上已送出未返回的文字约 10 秒时，暂停送下一句。合成结果始终立即收下，不按播放速度读。
- **超时**：模型或合成 `reply_timeout`（默认 10 秒）内没有动静就道歉。模型表明自己在推理时，等它下一句话的时间放宽到 `thinking_timeout`（默认 20 秒，从最后一次收到文字或提问算起，不会短于 `reply_timeout`，每次模型请求单独计算）；推理内容不播报、不保存、不写日志。尚未出声时可重试的错误会自动重试一次，超时不重试模型。识别连续失败 3 次则断开连接。
- **没人说话**：开麦 `idle_hangup` 后断开。

全部参数见配置的 `voice` 段。

## 厂商连接的限制

所有厂商连接经 `internal/infra/egress`：只连公网地址，拒绝本机网卡地址与 `voice.blocked_vendor_networks`（默认空）列出的网段，端口只允许 443 和 `voice.extra_vendor_ports`（默认空）；`voice.allow_private_vendor_addresses`（默认 false）关闭全部检查。响应大小有上限（见 `docs/quickstart.md` 4.3）。新增适配器时用 `egress.WithLimits` 设置自己的上限；引入能联网的依赖须按 `test/arch/egress_test.go` 的提示登记。

## 配置何时生效

配置在每次开始聆听时检查，超过 `settings_max_age`（默认 30 秒）就在后台重读，不让当前这句等待。所以改了智能体、音色或密钥后，正在通话的设备在下一两轮生效（识别比模型晚一轮，因为识别先开始）；新连接立即生效。

语言：智能体的语言，其次设备上报的，最后租户默认。凭据按“完全一致的语言 → 同一语言 → 默认 → 未标语言”选择；合成凭据由音色的厂商决定。音色只是“厂商 + 厂商音色 id”一行数据，不假定是预置音色。

## 记录

写入由后台协程按顺序进行，队列上限 256 条，失败重试 3 次；正常断开时最多用 8 秒写完。放弃的记录计入 `aiiot_voice_records_lost_total`。

记忆按“设备 + 智能体 + 主人”保存。超过 `memory_turns` 轮后，较早的部分在后台压缩成摘要。被拒绝或被审核拦下的轮次照常入库，但不再给模型看。

## 说话人

设置了 `Embedder` 和 `Members` 才启用，成员为空时等同关闭。

- 仅个性化：不等待，结果没出来就用上一位的名字，但不给成人权限。
- 成人专用工具：等到 `speaker_timeout`；设备锁：最晚在说完话约 600 毫秒后决定。超时都按“认不出”处理。
- 锁：`soft` 对陌生人只寒暄，不给工具和记忆；`strict` 不回应陌生人，识别不可用时说一句提示。
- 很短的话沿用同一次对话里上一次的结果。
- `Observer` 在一轮结束后于后台调用，不影响对话。

认不出的人一律按孩子对待。

## 扩展

新增厂商：在 `asr/`、`llm/`、`tts/` 或 `speaker/` 下建子包，实现对应的 `Provider`（或 `Embedder`），在 `init` 里 `Register`，再到 `cmd/aiiotd/plugins.go` 空导入。之后凭据行的 `provider` 写该名字即可。

其他部件用 `voice.Extend` 接入，同样在 `init` 里调用：

```go
func init() {
	voice.Extend(func(env capability.Env, d *voice.Deps) error {
		d.Tools = newDeviceTools(env)
		return nil
	})
}
```

可以设置 `Tools`、`Embedder`、`Members`、`Locks`、`Observer`，也可以替换 `Moderator`、`Settings`、`Archive`。

新增平台用语的语言：在 `phrases.go` 的 `catalogue` 加一列，并在 `catalogueTags` 登记。

## 测试

引擎测试用 `testing/synctest` 的虚拟时间和假厂商，结束时仍有协程存活即失败。数据库测试默认跑 SQLite，设置 `AIIOT_TEST_POSTGRES_DSN` 后加跑 PostgreSQL。
