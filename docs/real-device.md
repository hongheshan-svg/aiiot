# 真机首次联调手册

用一块 ESP32-S3 开发板和未修改的 xiaozhi-esp32 固件，接本机（macOS）上的平台，完成：签到 → 激活 → 第一次对话。

**本手册全部来自读代码和文档，还没有接过任何真机。** 依据是仓库 `9e33443` 的平台代码（唤醒应答、设备重置和设备工具部分按之后的代码更新）和固件提交 `275a70764fb24fb7c9bd0e2aee5112d51a313902`（2.6.1）。

出处记号：

| 记号 | 含义 |
|---|---|
| `固件:` | 仓库内副本 `docs/reference/xiaozhi-esp32/` 下的路径 |
| `[网]` | 2026-12-25 从公开网页取得，仓库副本里没有。固件文件取自同一提交；两个网络组件取自 Espressif 组件库的 `78/esp-ml307` 3.8.3（清单要求 `~3.8.3`）和 `78/esp-wifi-connect` 4.0.0（清单要求 `~4.0.0`） |
| `[经验]` | ESP32 / macOS 的通用做法，不是从上述来源核实的，以实际为准 |

## 0. 先知道这四件事

1. **音量可以用 App 或语音调，但明文链路上默认拒绝。** 平台已是设备工具的 MCP 客户端（[device-tools.md](device-tools.md)）。联调用的 `ws://` 没有加密，要先对产品执行 `bin/aiiotd product set <产品标识> --allow-plaintext-control`（第 4 节），否则对话照常、控制被拒绝。第一次联调先验收对话，再测音量。
2. **官方预编译固件是英文版。** 设备上报 `en-US`，唤醒词是 “Hi, ESP”，默认对话会变成英文。第 3 节给出不重新编译就让对话说中文的办法。
3. **唤醒后约 1 秒没人接着说话，才会听到应答**（角色的开场白，没有则是“我在呢。”/“I'm here.”）。唤醒后直接说问题也可以，这时没有应答。固件自己不放提示音。
4. **擦除或整片重刷已经绑定的板子后，要在电脑上执行 `bin/aiiotd device reset`**（会删除绑定和对话记录，见第 6 节）。

前置条件：豆包语音识别、合成和大模型的真实凭据，并先在电脑上单独验证通过（用正在编写的 `tool/real-trial.sh`；配置方法见 `docs/quickstart.md` 第 4 节）。没通过之前不要拿板子排查对话问题。

## 1. 开发板

### 需要你告诉我们

- 确切的板子型号（丝印、购买页链接、正反面照片）。
- Flash 和 PSRAM 的容量与类型（模组丝印，如 `N16R8`）。
- 麦克风、扬声器和功放的型号与接线（板载还是自己接）。
- 有没有屏幕；有的话型号、分辨率、接口。
- 有哪些按键；有几个 USB 口。
- 这块板子以前有没有刷过小智固件、连过别的服务器。

### 固件怎样区分板型

编译时用 `CONFIG_BOARD_TYPE_*` 选定一块板（`固件: main/Kconfig.projbuild` 的 `choice BOARD_TYPE`），每块板的引脚写死在固件里，**选错板型通常表现为没声音、黑屏或反复重启**。设备上报的 `board.type` 来自该板的 `config.json`（`固件: docs/custom-board_zh.md`）。

`BOARD_TYPE` 里常见的 ESP32-S3 板（不完整）：

- 面包板接线：`bread-compact-wifi`（S3 目标的默认值）、`bread-compact-wifi-lcd`、`bread-compact-wifi-s3cam`
- 乐鑫：ESP32-S3-BOX / BOX-3 / BOX-Lite、Korvo-2 V3、LCD-EV-Board
- 立创实战派（`LICHUANG_DEV_S3`）、正点原子 ATK-DNESP32S3 系列、M5Stack CoreS3 / AtomS3R、微雪 ESP32-S3 系列、LILYGO 多款

### 通用开发板 + 外接麦克风和功放

对应 `bread-compact-wifi`。`[网] main/boards/bread-compact-wifi/config.h`、`sdkconfig.defaults`、`sdkconfig.defaults.esp32s3`：

- 需要 **16MB Flash + 8MB 八线（Octal）PSRAM**（即 `N16R8` 一类）。其他容量要改配置重新编译。
- I2S 数字麦克风：WS=GPIO4，SCK=GPIO5，DIN=GPIO6
- I2S 功放：DOUT=GPIO7，BCLK=GPIO15，LRCK=GPIO16
- I2C OLED（可不接）：SDA=GPIO41，SCL=GPIO42。默认固件是 128×32，128×64 用变体 `bread-compact-wifi-128x64`
- 按键：BOOT=GPIO0，对讲=GPIO47，音量＋=GPIO40，音量－=GPIO39

只有裸开发板（没有麦克风和功放）也能验证配网、签到、激活（激活码看串口日志），但不能对话。

## 2. 烧录固件

### 路线 A：预编译固件（推荐先走）

`[网]` GitHub 发布页 `78/xiaozhi-esp32` 的 `v2.6.1`，由本仓库固定的同一提交构建（ESP-IDF 6.1.0），170 个板型目录、205 个变体。每个压缩包里是一个 `merged-binary.bin`。

```sh
brew install esptool          # [经验] 本机目前没有
# 把 <变体> 换成实际板型，例如 bread-compact-wifi
curl -LO https://github.com/78/xiaozhi-esp32/releases/download/v2.6.1/v2.6.1_<变体>.zip
curl -LO https://github.com/78/xiaozhi-esp32/releases/download/v2.6.1/SHA256SUMS
shasum -a 256 v2.6.1_<变体>.zip        # 与 SHA256SUMS 里的值对比
unzip v2.6.1_<变体>.zip
```

连线与烧录 `[经验]`：

- 用**能传数据**的 USB 线。开发板有两个 USB 口时，任选其一；认不到或看不到日志就换另一个。
- `ls /dev/cu.*`，插拔前后对比，找到端口。
- 连不上时手动进下载模式：按住 BOOT，按一下 RESET，再松开 BOOT。烧完按 RESET。

```sh
esptool --chip esp32s3 -p <端口> flash_id        # 确认芯片和 Flash 容量
esptool --chip esp32s3 -p <端口> erase_flash     # 仅限还没在本平台激活过的板子
esptool --chip esp32s3 -p <端口> write_flash 0x0 merged-binary.bin
```

（`write_flash 0x0` 的用法见 `固件: docs/custom-assets.md`；新版 esptool 也写作 `write-flash` 等。）

预编译固件的默认 OTA 地址是官方服务器（`固件: main/Kconfig.projbuild` 的 `OTA_URL`）。**先在配网页里改好地址再让它连网**（第 4 节）。

### 路线 B：从源码编译

需要中文固件、把地址编译进去、或板子不在发布列表时才走。

- ESP-IDF **6.0.1 或更高**（`[网] main/idf_component.yml`），发布构建用 6.1（`[网] .github/workflows/release.yml`）。
- 本机现状：有 `git`、`brew`、`cmake`、`python3`（3.15.3）、`screen`；**没有** `idf.py`、`esptool`、`ninja`、`dfu-util`、`ccache`。
- 粗略估计（未实测）：下载 1–3 GB，占盘 3–6 GB，首次安装 20–60 分钟，首次编译 5–15 分钟。
- Python 3.15 很新，ESP-IDF 是否支持未核实；安装失败时换一个较旧的 Python。

```sh
brew install cmake ninja dfu-util                 # 以下安装步骤为 [经验]
git clone -b release/v6.1 --recursive https://github.com/espressif/esp-idf.git
./esp-idf/install.sh esp32s3
. ./esp-idf/export.sh

git clone https://github.com/78/xiaozhi-esp32.git
cd xiaozhi-esp32
git checkout 275a70764fb24fb7c9bd0e2aee5112d51a313902
python3 scripts/build.py bread-compact-wifi --name bread-compact-wifi --language zh-CN
esptool --chip esp32s3 -p <端口> write_flash 0x0 build/merged-binary.bin
```

`build.py` 的用法见 `固件: docs/custom-board_zh.md`。`--language zh-CN` 时唤醒词自动选“你好小智”（`[网] scripts/build.py` 的 `build_board`）。

## 3. 电脑上的平台

让 Mac 和开发板在同一个 Wi-Fi。ESP32-S3 只支持 2.4 GHz `[经验]`。关闭路由器的“AP 隔离”，不要用访客网络。建议在路由器上给 Mac 固定地址：地址一变，板子里存的 OTA 地址就失效。

下面用示例地址 `192.0.2.10` 代表 Mac 的局域网地址。**每个终端**都要设同样的变量，并在同一目录执行（`docs/quickstart.md` 第 2、3 节）。

```sh
ipconfig getifaddr en0                                   # 查 Mac 的局域网地址
export AIIOT_HTTP__PUBLIC_URL=http://192.0.2.10:8080
make build
bin/aiiotd setup --locale zh-CN                          # 记下打印的签到地址和产品标识
# 配置 asr、llm、tts 凭据：见 quickstart 第 4 节
bin/aiiotd serve
```

让对话说中文（预编译固件必做）。没有指定语言的角色跟随设备上报的语言（`internal/capability/voice/settings.go` 的 `Load`），所以给产品换一个指定了 `zh-CN` 的角色。顺带加一句开场白，听到它就说明下行声音通了：

```sh
bin/aiiotd voice create --name 中文女声 --provider doubao --voice-id zh_female_vv_uranus_bigtts --language zh-CN
bin/aiiotd agent create --name 小星 --language zh-CN --voice <音色 id> --greeting 你好呀
bin/aiiotd product set <产品标识> --agent <角色 id>
```

设备界面和提示语音仍是英文，唤醒词仍是 “Hi, ESP”。

macOS 防火墙：弹窗询问是否允许 `aiiotd` 接受传入连接时点“允许” `[经验]`。用手机（同一 Wi-Fi）浏览器打开 `http://192.0.2.10:8080/healthz`，能打开才说明局域网可达。

## 4. 让固件连到我们的服务器

### 固件从哪里取 OTA 地址

| 方式 | 要重新编译吗 | 依据 |
|---|---|---|
| NVS 里的 `wifi/ota_url`（优先） | 不要 | `固件: main/ota.cc` 的 `GetCheckVersionUrl` |
| 配网页的高级设置里的自定义 OTA 地址（写入上面这一项） | 不要 | `[网] main/boards/common/portal_settings.cc`；`[网]` esp-wifi-connect `README.md` |
| 编译选项 `CONFIG_OTA_URL`（上面为空或不合法时用） | 要 | `固件: main/Kconfig.projbuild` |

没有别的途径：服务器的应答改不了 OTA 地址（`main/ota.cc` 只把应答里的 `mqtt`、`websocket` 存入 NVS）。

地址要求（`Ota::IsValidUrl`）：以 `http://` 或 `https://` 开头，不超过 255 字节，没有空格和非 ASCII 字符。不合法时固件**悄悄改用默认的官方地址**，只在串口打一条 `Ignoring invalid saved OTA URL`。

### 填什么

```text
http://192.0.2.10:8080/d/<产品标识>/xiaozhi/ota/
```

不带产品标识的 `http://192.0.2.10:8080/xiaozhi/ota/` 只有在服务端配置了 `xiaozhi.default_product`（环境变量 `AIIOT_XIAOZHI__DEFAULT_PRODUCT`）或品牌的自定义域名匹配时才可用，否则返回 404（`internal/gateway/protocol/xiaozhi/product.go` 的 `resolve`）。联调用带标识的。结尾的 `/` 有无皆可（`xiaozhi.go` 的 `Mount`）。

### 配网步骤

1. 没有存过 Wi-Fi 时开机自动进入配网：热点名 `Xiaozhi-…`，屏幕和语音给出网页地址（`[网] main/boards/common/wifi_board.cc`）。没有屏幕就看串口日志。
2. 手机连热点，打开网页。**先在高级设置里填 OTA 地址并保存**，再选 Wi-Fi、输密码。
3. 以后要改地址：上电后、连上网之前按一下 BOOT（`[网] compact_wifi_board.cc`），或让 Wi-Fi 连接失败超过 60 秒，都会回到配网。其他板型的按键可能不同。

### 固件期望的应答

`固件: main/ota.cc` 的 `CheckVersion`，平台在 `http.go` 的 `checkIn` 生成：

- `websocket.url`、`token`、`version`：保存到 NVS。**应答里不能有 `mqtt`**，有就优先走 MQTT；平台不发。
- `server_time`：设时钟和时区。
- `firmware`：平台回设备自己的版本号、空 `url`，不会触发升级。
- `activation`：`code`、`message`、`challenge`，仅未激活时有。

### 明文还是加密

- 固件**接受** `http://` 和 `ws://`，不要求私网用 TLS（`main/ota.cc` 的 `IsValidUrl`；`[网]` esp-ml307 `src/web_socket.cc`：只有 `wss` 走 TLS）。
- `https` / `wss` 用 ESP-IDF 内置的公共 CA 证书包校验（`[网]` esp-ml307 `src/esp/esp_ssl.cc` 的 `esp_crt_bundle_attach`），没有证书固定，也没有跳过校验的开关。**自签名或私有 CA 证书会握手失败**，要用必须重新编译并把 CA 加进证书包（`[经验]`，做法未验证）。第一次联调用明文。
- 平台这边：`ws://` 连接上对话照常，控制默认拒绝（`link_not_encrypted`），按产品放开：

```sh
bin/aiiotd product set <产品标识> --allow-plaintext-control   # 链路上任何人都能伪造指令，仅限本地联调
```

- `AIIOT_HTTP__PUBLIC_URL` 必须是局域网地址：应答里的 WebSocket 地址由它拼出（`address.go` 的 `socketURL`）。

## 5. 激活

出厂没有烧录序列号的板子发 `Activation-Version: 1`（`固件: main/ota.cc` 的 `SetupHttp`），激活请求体是 `{}`。产品保持默认的“不要求密钥证明”。

1. 设备签到，平台返回 6 位激活码。设备显示提示文字并逐位播报（`固件: main/application.cc` 的 `ShowActivationCode`）；串口也有一行 `Alert [link] …`，含激活码。
2. 电脑上确认（手机 App 的绑定以后可用同一个码）：

```sh
bin/aiiotd device confirm <激活码>
bin/aiiotd device list
```

3. 设备每 3 秒问一次 `…/ota/activate`（202 表示等待），10 次后重新签到并再次播报（`CheckNewVersion`）。确认后收到 200，再签到拿到令牌，进入待机。

| 情况 | 表现 |
|---|---|
| 有效期 | 默认 10 分钟（`xiaozhi.activation_code_ttl`）。剩不到十分之一时下次签到换新码（`internal/device/device.go` 的 `record`） |
| 输错码 | 命令报 `no such activation code`，设备不受影响，继续等 |
| 码过期 | 命令报 `activation code has expired`；等设备报出新码 |
| 重复确认 | 报 `already activated` |

不要在激活过程中按 BOOT 或喊唤醒词，这会打断当前一轮等待。

## 6. 身份与重刷

设备号是 MAC；`Client-Id` 是固件生成后存在 NVS 的 UUID，擦除 NVS 或整片重刷会换新的（`固件: docs/websocket_zh.md` 第 2 节）。已激活设备换了 `Client-Id`，平台视为另一个客户端：签到返回空令牌且没有激活码（`http.go` 的 `StateForeign`），服务日志出现 `check-in with another client id`，对话时连接被拒。

只有**已绑定**的设备会这样。没有绑定过的（例如只用 `device confirm` 激活、板子没有序列号）直接接纳新标识，不用处理。已绑定的用：

```sh
bin/aiiotd device reset <MAC 或设备 id>          # 有绑定时拒绝，并列出将删除的数量
bin/aiiotd device reset <MAC 或设备 id> --yes
```

重置删除的内容与主人解绑相同（绑定、对话和录音、角色设置、影子、最新值、待发指令），保留设备行、序列号、分组和名称。之后让设备重启签到，会拿到新的激活码。规则见 [domain-model.md](domain-model.md) 的“换了客户端标识的设备”。指标 `aiiot_xiaozhi_foreign_client_checkins_total` 在涨就是这种情况。

## 7. 第一次对话

### 过程

唤醒：喊唤醒词，或按一下 BOOT（`[网] compact_wifi_board.cc`；`固件: main/application.cc` 的 `HandleToggleChatEvent`）。

1. 设备建立 WebSocket，请求头 `Authorization`、`Protocol-Version`、`Device-Id`、`Client-Id`，发 `hello`，**10 秒**内要收到服务器 `hello`（`固件: main/protocols/websocket_protocol.cc`）。
2. 唤醒词方式：先发唤醒词前后的一段音频，再发 `listen/detect`，然后 `listen/start`（细节见下文“唤醒之后”）。按键方式直接 `listen/start`。
3. 无回声消除的板子用 `auto` 模式：播放时不收音，播完再发 `listen/start`。
4. 音频上行 Opus 16 kHz 单声道 60 ms 一帧；下行 24 kHz 60 ms。

打断：播放中喊唤醒词，或按 BOOT（发 `abort`）。聆听中按 BOOT 是关闭连接。默认固件在聆听时不检测唤醒词（`CONFIG_WAKE_WORD_DETECTION_IN_LISTENING` 默认关）。按住对讲键（GPIO47）是 `manual` 模式，松开即说完。

服务器关连接时设备回到待机，不报错，下次唤醒重新连接（`固件: main/application.cc` 的 `OnAudioChannelClosed`）。正常情况：没人说话 1 分钟平台会挂断（`voice.idle_hangup`）。另外固件超过 120 秒收不到任何数据帧也视连接已失效（`main/protocols/protocol.cc` 的 `IsTimeout`，ping 不算）。

### 唤醒之后

依据固件源码（`固件: main/application.cc`，待机时被唤醒词唤醒，默认配置 `CONFIG_SEND_WAKE_WORD_DATA=y`）：

- `HandleWakeWordDetectedEvent` → `BeginWakeWordInvoke` → `ContinueWakeWordInvoke`：进入连接状态，需要时建立连接；发唤醒词音频（`SendAudio`），发 `listen/detect`（`protocols/protocol.cc` 的 `SendWakeWordDetected`），随即 `SetListeningMode` 进入聆听。**不等服务器任何回应。**
- `HandleStateChangedEvent`（聆听）→ `StartListeningAudio`：发 `listen/start` 并打开麦克风。这条路径上**不放提示音**（`play_popup_on_listening_` 只在不发唤醒词数据时置位）。所以服务器不应答就什么都听不到。
- 此时收到 `tts/start`（`protocol_->OnIncomingJson`）：按普通回复处理，进入播放状态；非 `realtime` 模式会**关掉麦克风**，期间说的话丢失；`tts/stop` 后回到聆听，重新发 `listen/start`。固件不会主动“请求应答”。
- 播放中喊唤醒词（仅支持该检测的固件）或按 BOOT：发 `abort`。`listen/detect` 只在从待机（或通知播放）唤醒时发；聆听或播放中再喊只发 `abort` / `listen/start`。

因此平台的做法（`internal/capability/voice/conversation.go`）：

- 收到 `listen/detect` 不立刻出声（紧接着的 `listen/start` 会打断它，而且会盖住用户的第一句话），而是在 `listen/start` 后**安静满 1 秒**才应答；这期间有人开口就不应答，直接处理他的话。应答还没出声时开口，同样放弃应答。
- 应答内容是角色的开场白，没有则是按对话语言的一句短语；不调用语言模型，不记为对话。角色的 `wake_reply` 关闭后唤醒时不出声。
- 唤醒词那段音频有意丢弃（识别了只会被当成问题），计数 `aiiot_voice_wake_word_frames_dropped_total`。
- 代价：唤醒后停顿超过 1 秒才开口的人，开头可能撞上应答（无回声消除时麦克风已关）。说完唤醒词直接接问题，或等应答放完。建立连接期间固件没有录音，这段时间说的话本来就会丢。

### 固件发的和平台认的

逐项对照 `固件: main/protocols/`、`main/application.cc` 与 `internal/gateway/protocol/xiaozhi/session.go`。“仅模拟器”指只有 `internal/sim` 覆盖过。

| 固件行为 | 平台处理 | 结论 |
|---|---|---|
| `hello.version`、`session_id` | 不读；帧格式看请求头 `Protocol-Version` | 一致 |
| `features`：`mcp`、`mcp_20260728`、`udp_probe`、`aec`、`glyph_push` | 只读 `mcp` | `aec`、`glyph_push` 被忽略 |
| `text_font`（带字库的固件会发） | 忽略；不推送字形 | 生僻汉字可能显示不出 |
| `audio_params` = opus/16000/1/60 | 接受 | 仅模拟器 |
| 帧格式 1、2、3 | 都支持；默认下发 1 | 2、3 仅模拟器，保持默认 |
| 唤醒词音频在任何 `listen/start` 之前到达 | 有意丢弃并计数 | 不做声纹或二次唤醒校验；“唤醒词+问题”一口气说完时，问题开头可能丢 |
| `listen/detect` | 安静后应答（见“唤醒之后”） | 仅模拟器 |
| `listen/start` 的 `auto`、`manual`、`realtime`，`listen/stop` | 支持 | `realtime` 只在有回声消除的固件出现，未经真实回声验证 |
| `abort`（带或不带 `reason`） | 停止播放，发 `tts/stop` | 按键打断后设备要等 `tts/stop` 才回到聆听；仅模拟器 |
| `mcp` | 平台作为客户端发现并调用工具 | 仅模拟器 |
| 收到 WebSocket 关闭帧后只触发断开回调，不回关闭帧（`[网] web_socket.cc`） | 服务端关闭可能多等几秒 | 未测 |
| 握手的 `Host` 不带端口（`[网] web_socket.cc`） | 设了 `public_url` 时不依赖它 | 未测 |
| 只在主任务里回 pong | 平台每 30 秒 ping（`gateway.ping_interval`） | 未测 |
| 接收 `stt`、`llm`、`tts` 的 `start`/`sentence_start`/`stop` | 平台发的正是这些 | 一致 |

## 8. 设备工具

原版固件注册的工具（`[网] main/mcp_tools.cc`；`固件: docs/mcp-usage.md`）。平台连上后自动发现（[device-tools.md](device-tools.md)）。

| 工具 | 参数 | 条件 |
|---|---|---|
| `self.get_device_status` | 无 | 都有 |
| `self.audio_speaker.set_volume` | `volume`：0–100 整数 | 都有 |
| `self.screen.set_brightness` | `brightness`：0–100 | 有背光 |
| `self.screen.set_theme` | `theme`：`light` / `dark` | 彩屏（LVGL） |
| `self.camera.take_photo` | `question`：字符串 | 有摄像头 |

另有仅用户可见的重启、升级固件、系统信息等（`withUserTools: true` 才列出），以及各板自带工具（`bread-compact-wifi` 有一个接在 GPIO18 的灯）。

第一个控制测试（先放开明文控制，第 4 节）：对玩具说“把音量调到三十”，或在 App 里拖音量；再看设备音量和 App 里上报的值。没打开开关时，语音会说做不到，App 里的值弹回原位。状态工具返回的 JSON 结构是推断的，真机上 App 读不到音量时只需改产品的 `read.path`。产品需要有能力 `mcp` 和 `telemetry`（`setup` 建的玩具产品自带）。

## 9. 看现场

### 串口

```sh
screen /dev/cu.<端口名> 115200        # 退出：Ctrl-A 然后 K。波特率为 [经验]
```

监视器占着端口时不能烧录。装了 ESP-IDF 也可以用 `idf.py -p <端口> monitor`。引导程序日志是关闭的（`[网] sdkconfig.defaults`）。

正常时依次出现（字样来自 `固件: main/` 和 `[网] wifi_board.cc`、`web_socket.cc`）：

| 阶段 | 日志 |
|---|---|
| 联网 | `Connected to WiFi: …`、`Network connected` |
| 签到 | `Current version: 2.6.1`、`No mqtt section found !`、`Server timezone offset: 480 minutes` |
| 激活 | `Alert [link] …`、`Activating... 1/10`，确认后 `Activation successful`、`Activation done` |
| 连接 | `Wake word detected: …`、`Connecting to websocket server: ws://… with version: 1`、`WebSocket handshake done`、`Session ID: …` |
| 对话 | `>> 识别到的文字`、`<< 回复的句子` |
| 结束 | `Websocket disconnected` |

### 服务端

- `http request`：看 `path` 和 `status`。签到应为 200；404 产品标识错；400 请求头或 `Host` 不对；403 产品要求预登记或证明。
- `session started` / `session ended`（带 `reason`）、`session not established`、`protocol error`。
- `speech recognition failed`、`speech synthesis failed`、`the turn failed`。
- 指标：

```sh
curl -s http://127.0.0.1:9090/metrics | grep -E 'aiiot_(gateway|voice)_'
```

重点看 `aiiot_gateway_connections`、`connections_rejected_total`、`connections_closed_total`、`messages_total`（上行音频在涨说明麦克风数据到了）、`aiiot_voice_provider_errors_total`、`aiiot_voice_stage_seconds`。

## 10. 当天清单

按顺序做，一步不过不往下走。

| # | 步骤 | 期望 | 失败先查 |
|---|---|---|---|
| 1 | 跑 `tool/real-trial.sh` 验证真实语音和大模型 | 识别、回复、合成都通 | 凭据、`resource_id`、音色是否开通 |
| 2 | 确认板型与接线（第 1 节） | 有对应的发布变体 | Flash/PSRAM 是否匹配 |
| 3 | 设 `public_url`，`setup`，配角色，`serve` | 打印局域网签到地址 | 变量是否每个终端都设了 |
| 4 | 手机访问 `/healthz` | 能打开 | Mac 防火墙；三者同一网络；AP 隔离 |
| 5 | 下载、校验、烧录 | 烧录成功并重启 | 数据线、端口、手动下载模式 |
| 6 | 开串口监视 | 有日志，没有反复重启 | 换 USB 口；板型是否选错 |
| 7 | 配网页先存 OTA 地址再连 Wi-Fi | `Connected to WiFi` | 2.4 GHz；密码 |
| 8 | 签到 | 服务日志 `status=200`，设备报激活码 | 没有请求：地址是否填错而回退到官方地址、防火墙；404：产品标识 |
| 9 | `device confirm` | `Activation successful`；`device list` 为 `active` | 码是否过期 |
| 10 | 按 BOOT 唤醒 | 安静约 2 秒后听到开场白（配了的话），`session started` | 令牌被拒：第 6 节；握手超时：`ws` 地址 |
| 11 | 说一句中文 | 串口有 `>>` 和 `<<`，听到回复 | 上行音频指标不涨：麦克风接线；有 `<<` 没声音：功放接线；英文回复：第 3 节的角色 |
| 12 | 用唤醒词唤醒，先不说话 | 约 1 秒后听到应答，之后可以对话 | 唤醒词是 “Hi, ESP”；看日志有没有 `session started` |
| 12a | 唤醒后直接说问题 | 没有应答，直接回答；开头不缺字 | 缺字：停顿超过 1 秒撞上了应答 |
| 13 | 播放中打断（BOOT，再试唤醒词） | 停止播放，进入聆听 | 无回声消除时唤醒词打断可能不灵 |
| 14 | 静置 2 分钟后再唤醒 | 重新连接成功 | `session ended` 的 `reason` |
| 15 | 断电重启 | 不用重新激活，直接待机 | `check-in with another client id`：NVS 被擦过，用 `device reset` |
| 16 | 放开明文控制后调音量（第 8 节） | 音量改变 | 指标 `aiiot_gateway_control_refused_total`；`read.path` |

**“能对话但调不了音量”**：先查明文控制开关（第 4 节）和指标 `aiiot_gateway_control_refused_total`。

## 11. 未决风险

按挡住联调的可能性从高到低。

1. **板子与固件不匹配**（PSRAM 类型、引脚、麦克风或功放型号）：无声或重启。
2. **真实厂商接口从未连通过**：鉴权、音频格式、时延都可能出问题。靠清单第 1 步先排除。
3. **网络不可达**：`public_url`、防火墙、AP 隔离、5 GHz。
4. **预编译固件是英文版**：不配中文角色就是英文对话；`[网]` 发布流程没有传 `--language`，`build.py` 默认 `en-US`。
5. **重刷或擦除后，已绑定的设备被当作陌生客户端**：`device reset`（第 6 节），对话记录随之删除。
6. **唤醒应答的时机**：1 秒的静默期只对模拟器测过，真人习惯和真实网络时延下可能需要调整。
7. **打断与回声**：通用板没有回声消除，打断体验和 `realtime` 模式都未经真机验证。
8. **连接细节只对模拟器测过**：关闭帧、ping/pong、空闲断开与重连。
9. **设备工具只对模拟器测过**：工具名、参数和状态 JSON 需用真机核对。
10. **私有证书的 TLS** 不重新编译无法使用；公网正式部署要用公共 CA 证书。

仓库副本里没有、仍待确认的：官方文档站的网页烧录工具是否提供中文固件及其版本（`[网] README_zh.md` 指向该教程，本手册未核对）；板级代码只看过 `bread-compact-wifi`，其他板的按键和进入配网的方式以该板源码为准；串口波特率和走哪个 USB 口。
