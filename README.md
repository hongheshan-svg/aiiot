# aiiot

通用 AI IoT 平台：同一个二进制 `aiiotd` 既能单机零依赖运行，也能按角色（`gateway` / `api` / `worker`）组成集群。首期打通兼容小智（xiaozhi-esp32）协议的 AI 玩具：设备接入、语音对话、管理后台与 App。

当前进度：M1 的 WebSocket 部分完成。兼容小智固件的设备可以签到、激活、对话和打断，用命令行完成初始化和厂商配置，见[快速开始](docs/quickstart.md)。已用设备模拟器和假厂商走通整条链路，真实厂商和真机尚未联调；WebRTC 接入、管理后台和 App 接口在后续里程碑。

## 构建前提

- Go 1.27
- C 工具链（构建启用 CGO）
- libopus，并能被 pkg-config 找到（从 M1 起需要），macOS：`brew install opus pkg-config`

## 常用命令

```sh
make check    # 格式、vet、staticcheck、测试（含端到端）
make build    # 生成 bin/aiiotd
make sim      # 生成 bin/aiiot-sim，设备模拟器
make build-demo   # 生成 bin/aiiotd-demo，内置假厂商，只用于演示和测试
make run      # 以 deploy/standalone/aiiot.yaml 单机启动

bin/aiiotd version
bin/aiiotd config check --config deploy/standalone/aiiot.yaml   # 校验并打印脱敏后的配置
```

配置示例：[单机](deploy/standalone/aiiot.yaml)、[集群](deploy/cluster/aiiot.yaml)。玩具用 MQTT+UDP 见 [docs/protocol-xiaozhi-mqtt.md](docs/protocol-xiaozhi-mqtt.md)。任何配置项都能用环境变量覆盖，例如 `AIIOT_STORE__DSN`。

## 监听端口

- `http.listen`（默认 `:8080`）：面向设备、App 与后台。`/healthz`、`/readyz` 只返回状态；接口文档在 `/api/openapi.json`。
- `ops.listen`（默认 `127.0.0.1:9090`，在配置文件里留空则关闭）：运维专用，提供 `/metrics`、`/healthz`、`/readyz`（列出故障组件）和 `/info`。没有鉴权，只能放在内网。

## 文档

- [快速开始](docs/quickstart.md)：在一台机器上跑起来。
- [首期计划](docs/plan-phase1.md)：架构、接口与里程碑。
- [数据模型](docs/domain-model.md)、[App 设计](docs/app-design.md)。

## 许可

本仓库的源码公开可见，但**不是开源软件**。它以 [Business Source License 1.1](LICENSE) 发布：

- 可以阅读、复制、修改，以及用于学习、测试、评估等非生产用途。
- 用于生产环境或对外提供服务，需要向许可人取得商业授权。
- 每个版本在公开满四年后，自动改为按 GNU 通用公共许可证（GPL）2.0 或更高版本授权。

仓库里属于第三方的内容（设备协议的参考资料等）仍按各自的许可，见 [NOTICE](NOTICE)。
