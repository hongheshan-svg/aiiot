# aiiot

通用 AI IoT 平台：同一个二进制 `aiiotd` 既能单机零依赖运行，也能按角色（`gateway` / `api` / `worker`）组成集群。首期打通兼容小智（xiaozhi-esp32）协议的 AI 玩具：设备接入、语音对话、管理后台与 App。

当前进度：M0 完成。配置、存储（SQLite / PostgreSQL）、消息总线（内嵌 / 外部 NATS）、键值（内存 / Redis）、对象存储（本地 / S3）和音频编解码都已就绪，`make run` 能以单机模式启动；设备接入和业务接口从 M1 开始。

## 构建前提

- Go 1.27
- C 工具链（构建启用 CGO）
- libopus，并能被 pkg-config 找到（从 M1 起需要），macOS：`brew install opus pkg-config`

## 常用命令

```sh
make check    # 格式、vet、staticcheck、测试
make build    # 生成 bin/aiiotd
make run      # 以 deploy/standalone/aiiot.yaml 单机启动

bin/aiiotd version
bin/aiiotd config check --config deploy/standalone/aiiot.yaml   # 校验并打印脱敏后的配置
```

配置示例：[单机](deploy/standalone/aiiot.yaml)、[集群](deploy/cluster/aiiot.yaml)。任何配置项都能用环境变量覆盖，例如 `AIIOT_STORE__DSN`。

## 监听端口

- `http.listen`（默认 `:8080`）：面向设备、App 与后台。`/healthz`、`/readyz` 只返回状态；接口文档在 `/api/openapi.json`。
- `ops.listen`（默认 `127.0.0.1:9090`，在配置文件里留空则关闭）：运维专用，提供 `/metrics`、`/healthz`、`/readyz`（列出故障组件）和 `/info`。没有鉴权，只能放在内网。

## 文档

架构、接口与里程碑见 [docs/plan-phase1.md](docs/plan-phase1.md)。
