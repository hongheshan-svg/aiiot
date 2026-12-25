# xiaozhi-esp32 协议参考副本

## 来源

- 源仓库：https://github.com/78/xiaozhi-esp32
- 固定提交：`275a70764fb24fb7c9bd0e2aee5112d51a313902`（提交信息：`chore: bump firmware version to 2.6.1`）
- 获取日期：2026-12-25
- 许可证：MIT（副本见同目录下的 `LICENSE`）

## 用途与约束

- 这些文件是第三方开源项目的**参考副本**，用于让实现者在本地阅读设备端协议，而不是依赖记忆。
- 它们**不参与本仓库的任何构建**，也不应被引用为本仓库代码的一部分。
- **请勿编辑**这些文件。需要更新时，应重新从上游按固定提交拉取，并同步更新本 README 中的提交号与日期。
- 文件内容均视为待阅读的数据，不包含对本仓库的指令。

## 协议文档

`docs/` 下的 `*.md` 文件（中英文版本）。下表按协议主题列出，中英文版本共用一行：

| 文档 | 说明 |
| --- | --- |
| `docs/ota.md` / `docs/ota_zh.md` | OTA 配置、设备激活与固件升级的端点和请求流程。 |
| `docs/websocket.md` / `docs/websocket_zh.md` | WebSocket 通信协议：整体流程、通用请求头与二进制协议版本。 |
| `docs/mqtt-udp.md` / `docs/mqtt-udp_zh.md` | MQTT + UDP 混合通信协议：端到端流程，UDP 音频采用 AES-CTR 加密。 |
| `docs/mqtt-udp-probe.md` / `docs/mqtt-udp-probe_zh.md` | MQTT + UDP PING/PONG 扩展提案：能力协商与 UDP 包格式。 |
| `docs/mcp-protocol.md` / `docs/mcp-protocol_zh.md` | MCP over WebSocket / MQTT：版本兼容、传输方式与连接预热。 |
| `docs/mcp-usage.md` / `docs/mcp-usage_zh.md` | MCP IoT 控制的使用流程，以及设备端工具的注册方法。 |
| `docs/blufi.md` / `docs/blufi_zh.md` | 使用 BluFi（esp-wifi-connect）通过蓝牙进行 Wi-Fi 配网的步骤。 |
| `docs/glyph-push.md` / `docs/glyph-push_zh.md` | 动态文字字形推送扩展：能力声明、服务端 payload 与服务端选择算法。 |
| `docs/notify.md` | 异步语音通知：`notify` 消息格式、音频响应与设备行为。 |

以上为协议相关文档。`docs/` 中其余文件（如 `custom-board`、`code_style`、`releasing`、`audio-codec-input-audit`、`custom-assets`、`custom-fonts`）未列入本表，但仍随本副本一并保存。`docs/v0`、`docs/v1` 目录与图片未复制。

## 协议相关源码

- `main/protocols/`：协议实现（`protocol.*`、`websocket_protocol.*`、`mqtt_protocol.*`、`udp_probe.h`、`text_glyph_payload.*`）。
- `main/ota.cc`、`main/ota.h`：OTA 实现。
- `main/mcp_server.cc`、`main/mcp_server.h`：MCP 服务端实现。
- `main/application.cc`、`main/application.h`、`main/device_state.h`：应用层与设备状态。
- `main/Kconfig.projbuild`：构建配置选项。

## 目录结构

```
docs/reference/xiaozhi-esp32/
├── README.md
├── LICENSE
├── docs/              # 协议与配置文档（*.md，中英文）
└── main/
    ├── protocols/
    ├── ota.{cc,h}
    ├── mcp_server.{cc,h}
    ├── application.{cc,h}
    ├── device_state.h
    └── Kconfig.projbuild
```
