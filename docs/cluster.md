# 集群部署与运行

单机见 [quickstart.md](quickstart.md)。本文讲多节点：怎么起、怎么分角色、负载均衡器要做什么、升级与备份、按地区部署，以及故障演练实际测到的行为。容量与机器规模要等压测做完，另文给出。

## 在一台机器上起一个集群

`deploy/cluster` 是 3 个 `aiiotd`（默认三个角色都开）、PostgreSQL 18、3 个 NATS（JetStream）、Redis、S3 兼容存储和 HAProxy。

```sh
deploy/cluster/gen-env.sh      # 生成密钥到 deploy/cluster/.env（不进 git，已存在则不动）
docker compose -f deploy/cluster/compose.yaml up -d --build --wait
docker compose -f deploy/cluster/compose.yaml exec aiiotd-1 aiiotd setup --config /etc/aiiot/aiiot.yaml
docker compose -f deploy/cluster/compose.yaml exec aiiotd-1 aiiotd account create \
  --config /etc/aiiot/aiiot.yaml --username admin --role tenant_admin
```

容器里执行运维命令要带 `--config /etc/aiiot/aiiot.yaml`，否则命令按单机默认去找 SQLite。

`.env` 里的 `AIIOT_MASTER_KEY` 丢了，库里用它封存的内容就再也读不出来，按序列号派生的设备密钥也会变。

端口默认只绑在 `127.0.0.1`（用 `BIND_ADDR` 改）：

| 端口 | 用途 | 变量 |
|---|---|---|
| 18080 | HTTP、WebSocket、管理后台 | `HTTP_PORT` |
| 18500 | DTU | `DTU_PORT` |
| 18883 | MQTT（不加密） | `MQTT_PORT` |
| 18881–18883（UDP） | 各节点的语音 UDP，不经均衡器 | `UDP_PORT_1..3` |
| 18900 | 对象存储的签名链接 | `S3_PORT` |
| 19091–19093 | 各节点的运维端口（指标、健康、节点信息） | `OPS_PORT_1..3` |

设备要从别的机器连进来时，除了 `BIND_ADDR`，还要把 `PUBLIC_URL`、`DTU_PUBLIC_ADDRESS`、`MQTT_PUBLIC_ADDRESS`、`UDP_ADDRESS_1..3`、`S3_PUBLIC_ENDPOINT` 设成设备能访问的地址。可选的 Prometheus：加 `--profile metrics`。

`demo` 构建（`BUILD_TAGS=demo`）带假的语音厂商，只用于测试和压测，不能上线。

### 镜像与许可

镜像版本固定，都由使用者自己拉取运行，本项目不分发它们。

| 组件 | 许可 |
|---|---|
| PostgreSQL | PostgreSQL License |
| NATS | Apache-2.0 |
| Redis 7.2 | BSD-3-Clause（最后一个用此许可的大版本；也可换 Valkey） |
| MinIO（Chainguard 构建） | AGPL-3.0。作为独立服务使用，可换任何 S3 兼容存储 |
| HAProxy | GPL-2.0，原样运行 |
| Prometheus | Apache-2.0 |

`aiiotd` 镜像里静态链接了从官方发行包编译的 libopus（BSD）。

## 角色

| 角色 | 做什么 | 怎么扩 |
|---|---|---|
| `gateway` | 设备连接（WebSocket、MQTT+UDP、DTU）、会话、语音链路 | 按连接数和同时对话数加节点 |
| `api` | 管理后台和 App 的接口 | 按请求量加节点，通常 2 个起 |
| `worker` | 定时任务：过期指令、固件超时、清理、死节点设备判离线 | 2 个即可；每项任务靠数据库条件更新保证只生效一次 |

中小规模用 `all`。分角色的写法见 `compose.split.yaml`（`--roles gateway` 等），此时均衡器要按路径分流：设备路径是 `/d/`、`/xiaozhi/`、`/dtu/`、`/firmware/`，其余给 `api`（见 `haproxy.split.cfg`）。

节点之间不维护路由表：下发给设备的消息发到总线主题 `dev.<租户>.<设备>.down`，谁连着它谁收。应用数据不使用 JetStream 持久流。

## 每个节点的参数

| 项 | 默认 | 说明 |
|---|---|---|
| `gateway.max_connections` | 20000 | 超过就拒绝新连接；按内存设，见下 |
| `gateway.presence_interval` | 3m | 在线状态写库的间隔，决定空闲设备的数据库写入量 |
| `store.dsn` 的 `pool_max_conns` | 示例里 20 | 所有节点之和要小于 PostgreSQL 的 `max_connections` |
| `dtu.connections_per_source` / `mqtt.connections_per_source` | 256 | 见下文“均衡器后面的来源地址”；示例里 DTU 设为 2000 |
| `mqtt.max_opening` | 1024 | 同时在登录的连接数；单一来源最多占八分之一 |
| 文件描述符 | — | 每个设备连接一个，容器里设到 100 万以上 |
| `GOGC` 环境变量 | 100 | 空闲连接很多时调低可省内存：实测 25 时每个空闲 MQTT 玩具从约 120 KiB 降到约 94 KiB，代价是更多 CPU；对话多的节点不要调低 |

**`gateway.max_connections` 是保护节点的那道闸。** 节点不看自己还剩多少内存：连接数没到上限就一直接受，超过内存时整个进程被系统杀掉，所有设备一起掉线。实测每个空闲 MQTT 玩具约 135 KiB，另要给对话、重连高峰和数据库变慢时的积压留余量，按下式设：

`max_connections ≤ 节点可用内存 × 0.65 ÷ 135 KiB`

| 节点内存 | 建议上限 |
|---|---|
| 4 GiB | 20000（默认值） |
| 8 GiB | 40000 |
| 16 GiB | 80000 |

内存小于 4 GiB 的节点要调低默认值。单节点实测到过 50000（7 GiB，只保持了 90 秒，见[容量推算](capacity.md)），更大的是按比例推算；WebSocket 和网关类设备的单连接内存没有单独量过。

`ops.listen` 不做认证，只能放在内网。`ops.pprof` 默认关闭，只在排查问题时打开：内存和协程转储里可能有密钥。

## 负载均衡器

- 四层或七层都行，只需转发 TCP；**小智的语音 UDP 不经均衡器**，每个节点要有设备可达的地址（`mqtt.udp.public_address`）。
- **长连接**：WebSocket 和 MQTT 会保持数小时。空闲超时要长于心跳：WebSocket 每 30 秒 ping 一次，MQTT 固件的 keepalive 是 240 秒（示例给 MQTT 设 10 分钟，WebSocket 的 `timeout tunnel` 设 2 小时）。
- **健康检查**：用 `/readyz`（节点依赖的东西有一样不通就失败）。当所有节点的 `/readyz` 都失败时（比如 Redis 整个挂了），要退回按 `/healthz` 继续转发，否则还能工作的部分也一起没了。示例里的 `alive` 后端就是为此。
- **来源地址**：HTTP 用 `X-Forwarded-For`/`-Proto`，均衡器地址写进 `xiaozhi.trusted_proxies` 和 `api.trusted_proxies`。`X-Forwarded-Proto` 必须由均衡器自己设置。MQTT 用 PROXY protocol（`send-proxy-v2` 配 `mqtt.trusted_proxies`）。
- **均衡器后面的来源地址**：DTU 与 MQTT 一样支持 PROXY protocol（均衡器用 `send-proxy-v2`，地址写进 `dtu.trusted_proxies`；TLS 端口的头在 TLS 握手之前）。来自受信地址的连接必须带头，否则被关闭，所以健康检查要打到 HTTP 端口。
- **连接数上限（运维必须设置）**：Linux 默认的临时端口范围只有约 2.8 万个（32768–60999），均衡器到同一节点同一端口超过这个数就连不上。
  | 哪里 | 设置 | 示例里 |
  |---|---|---|
  | 均衡器 | `net.ipv4.ip_local_port_range = 1024 65535`（到每个节点端口约 6.4 万条；再多要让节点监听多个地址或端口，或均衡器用多个源地址） | 已设 |
  | 均衡器、节点 | 文件描述符（`nofile`）：均衡器每条连接用 2 个，示例设 1048576 | 已设 |
  | 均衡器 | HAProxy 的 `maxconn`（示例全局 20 万、每个监听 10 万） | 已设 |
  | 均衡器、有状态防火墙所在机器 | `nf_conntrack_max` 要大于连接数的两倍（进出各一条） | 未设，用系统值 |
- **摘除节点**：收到 SIGTERM 后节点按 `shutdown` 配置离开（示例 5 秒 / 30 秒 / 30 秒）：
  1. `/readyz` 立即失败，节点照常工作 `announce` 这么久，让均衡器把它摘掉（示例每 2 秒查一次、连续 2 次失败摘除）；
  2. 停止监听，没有对话的连接在 `idle_spread` 内均匀关闭，DTU 和 WebSocket 设备随即连到别的节点；
  3. 正在对话的连接等对话结束，最多再等 `conversation_limit`，到时强制关闭。

  停止节点的那一方（`stop_grace_period`、Kubernetes 的 `terminationGracePeriodSeconds`）要留够三者之和再加 20 秒。全为 0（单机默认）时立即关闭。
- **MQTT 玩具的 60 秒无法避免**：固件断开后固定等 60 秒才重连，这段时间玩具离线，平台改变不了。`idle_spread` 只是把同一节点上的玩具在时间上摊开，不会让它们早一点回来；固件自己不加抖动。
- 节点回来后，已经连到别处的设备不会搬回来，负载要靠之后的重连慢慢摊平。

## 时钟

所有节点必须用 NTP 同步。实测一个节点快 5 分钟时：

- 不会把健康的设备误判为离线（判定依据是“这段时间内 `last_seen_at` 没动过”，不比较各节点的时钟）。
- 节点连不上数据库时，它自己的清扫任务不会把仍连在本节点上的设备（含网关下挂设备）判为离线。`gateway` 与 `worker` 分开部署时没有这层保护；别的节点仍会判它们离线，连回来后恢复。
- **排队指令会提前过期**：有效期比偏差短的指令被快的节点当场判为过期（50 条里 11 条）。
- DTU 握手要求时钟差在 `dtu.clock_window`（5 分钟）内，偏差大的节点会拒绝 DTU。

节点之间每 30 秒经消息总线互报时间。相差超过 5 秒时：日志告警（`clocks disagree`，最多 5 分钟一条），运维端口 `/readyz` 的回应里带 `warnings`（仍返回 200，不摘除节点，否则时钟一偏就停服务），指标 `aiiot_clock_offset_seconds` 是其他节点相对本节点偏差的中位数。三个以上节点时能指出是哪一个偏了；只有两个时只能说两者不一致。指令有效期仍按各节点自己的时钟判断，所以告警要处理。

## 备份与恢复

| 要备份 | 说明 |
|---|---|
| PostgreSQL | 全部业务数据。用连续归档做时间点恢复；`pg_dump` 适合小库和升级前的快照 |
| `security.master_key`、`security.jwt_secret` | 和数据库分开保管；缺了主密钥，数据库备份里的厂商密钥和设备密钥无法使用 |
| 对象存储桶 | 固件、录音等文件，用存储自带的版本或复制 |

NATS 和 Redis 里没有需要备份的业务数据（限流计数、一次性值、验证码）。恢复时先恢复数据库和对象存储，再起节点。

## 滚动升级（含数据库迁移）

新版本启动时自动执行迁移。逐个替换节点：

1. 备份数据库。
2. 停一个旧节点，起新节点。第一个新节点执行迁移，此时其余旧节点照常服务。
3. 依次替换其余节点。

演练结果（`TestRollingUpdateWithMigration`）：新旧并存时设备和指令照常；395 条指令无丢失、无重复执行，3 条因连接断开记为 `connection_lost`。

### 一百万玩具滚动升级意味着什么

下面是按固件行为和配置**推算**的，没有实测过这个规模。假设 60 个节点、每个约 1.7 万个玩具，逐个替换：

- 每个节点的玩具在 30 秒内陆续断开，60 秒后在同样的 30 秒内陆续回来，全集群每秒约 560 次重连；任一时刻大约 1.7 万个玩具离线，每个玩具离线约 60 秒。
- 新节点如果在 60 秒内就绪，均衡器用 `leastconn` 时，回来的玩具大多会落到这个空节点上（它要能以每秒约 560 次接纳连接）；如果没就绪，其余 59 个节点各多接约 290 个。
- 所以每个节点平时要留出至少“一个节点的量 ÷ (节点数 − 1)”的余量，并能接住另一个节点同时故障。
- 一个节点约需 2～2.5 分钟（通知 5 秒 + 摊开 30 秒 + 启动 + 等重连 90 秒），整个集群约 2～2.5 小时，新旧版本要并存这么久。下一个节点要等上一个的玩具回来了再停。

**不能降级**：迁移只向前。执行过后，旧版本的节点一旦重启就拒绝启动（`the database schema is newer than this binary`），没有“向下迁移”。迁移本身必须对仍在运行的旧节点兼容（只加不改、不删），所以升级开始后尽快换完；新版本有问题时优先出修复版往前走。

确实要回退时只有从备份恢复这一条路，**备份之后写入的数据会丢**：

1. 停掉所有节点（新旧都停）。
2. 用升级前的备份恢复 PostgreSQL（时间点恢复到迁移之前）。
3. 起旧版本节点；对象存储里备份之后新增的文件可以留着。
4. 备份之后注册的设备、发过的指令、记录的告警需要重新处理。

## 按地区部署

一个地区一套完全独立的部署：自己的数据库、对象存储、NATS、Redis、密钥和域名，地区之间不同步，账号只在所在地区。

```yaml
node:
  region: eu                     # 出现在 /info 里，用于指标和日志
http:
  public_url: "https://eu.iot.example.com"
blob:
  s3:
    public_endpoint: "https://files-eu.example.com"
mqtt:
  tls:
    public_address: "mqtt-eu.example.com:8883"
dtu:
  tls:
    public_address: "dtu-eu.example.com:9501"
```

设备固件里的 OTA 地址决定它属于哪个地区；对象存储放在同一地区，数据不出地区。

## 故障时的行为（演练实测）

演练在 `test/cluster`，默认不运行：

```sh
go test -tags cluster -count=1 -v -timeout 30m ./test/cluster
```

它用 `docker compose -p aiiot-cluster-test` 起上面的集群（假语音厂商、缩短的间隔），结束后删掉；`AIIOT_CLUSTER_KEEP=1` 保留。

| 故障 | 实测 |
|---|---|
| 杀掉一个 gateway | WebSocket 玩具和 DTU 立即连到别的节点；再也没回来的设备由后台任务判离线；指令无丢失、无重复执行 |
| 同一设备的两条连接抢指令 | 1000 条里 904 成功、96 记 `connection_lost`，没有执行两次的 |
| 滚动重启全部节点 | 指令全部成功，接口无失败请求 |
| 一个 NATS 停掉 | 无影响 |
| Redis 停 30 秒 | 改进前：登录、指令、新的 DTU 连接、签到全部返回 500。改进后演练通过：见下文“Redis 停掉时” |
| PostgreSQL 停 30 秒 | 节点不退出，已连接设备不断开；接口、签到、新连接返回 500；恢复后立即继续。停机期间的失败登录不计入账号的尝试次数（演练查出过账号被锁 15 分钟，已修） |
| 对象存储停掉 | 设备和指令正常，只有读写文件的操作失败 |
| 节点连不上总线、连得上设备 | 它的设备保持在线，数据照常入库；指令靠节点定时查库送达（延迟最长 `command_check_interval`）；直接调用工具会返回设备离线；均衡器不再给它分新设备 |
| 节点时钟快 5 分钟 | 见“时钟” |
| 告警、在线消息流、固件批次跨节点 | 每台设备一条告警；消息流随设备换节点继续；30 台设备各升级一次，期间重启了一个节点 |
| 分角色部署 | 全部功能正常 |
| 杀掉一个节点（500 个空闲 MQTT 玩具，其中 100 个同时断电） | 其余 400 个约 60 秒后（固件的重连间隔）全部回到别的节点；断电的被判离线 |
| 逐个重启节点（500 个空闲 MQTT 玩具） | 每次约 167 个玩具离线约 70 秒（排空加固件的 60 秒）；节点回来后负载暂时不均，之后每次重启会重新摊开 |
| 均衡器重启（500 个连接同时断开） | 60 秒后同时重连。本机演练约 2 分钟全部回来，见下 |
| 停用一个有 500 个在线玩具的产品 | 接口 4 毫秒返回，0.3 秒内全部断开；停用期间连不进来；启用后下一次重连即回来 |

### Redis 停掉时

按用途分别处理，任何情况下不返回 500：

| 用途 | 停掉时 |
|---|---|
| 已发出的令牌（控制台、WebSocket、MQTT 设备） | 照常可用，不经过 Redis |
| 限流和计数（签到频率、激活失败、密码尝试、短信与注册的地址限制、确认码猜测、固件下载次数） | 改用节点内存里的计数：限制仍在，但按节点算，故障期间整个集群的上限是单节点上限乘以节点数。内存计数最多 10 万条、最长 24 小时，满了拒绝新的键 |
| 只能发生一次的事（幂等键、激活挑战、短信验证码及冷却、DTU 握手的随机数、消息流观看名额） | 拒绝：返回 503 和 `Retry-After`；DTU 的新连接被关闭 |

所以故障期间：登录、设备签到、控制台查看照常；**管理接口发不了指令**（它要求指令必带 `Idempotency-Key`，返回 503）；App 接口里幂等键是可选的，不带的照常下发；DTU 连不上来。恢复后自动回到共享计数。

在 Mac 的 Docker Desktop 上从宿主机同时发起几百个连接时，端口转发层会随机重置一部分（500 个里 0 到 108 个），集群网络内部发起的 3000 个同时连接全部成功。被重置的玩具要再等 60 秒。演练里的相应时限因此放宽；这不是平台的行为，但它说明了固件固定 60 秒、不带抖动的重连在任何一层丢连接时的代价。

## 压测

`cmd/aiiot-load` 是压测工具（参数见 `-help`）。单节点的重压测一条命令启动：

```sh
sh deploy/cluster/test/heavy.sh            # 全部步骤
sh deploy/cluster/test/heavy.sh idle-5k    # 只跑指定步骤
```

`smoke`（200 个玩具、20 个 DTU、约 1 分钟，不在默认步骤里）只用来确认脚本、看门狗、剖面和清理能用。运行中往 `OUT/min_free_gb` 写一个很大的数即可让它停下。

步骤：空闲 MQTT 玩具 5 千 / 2 万 / 3.5 万 / 5 万，手动和自动断句的对话 100 / 500 / 1000（另有 `auto-750`），DTU 500 / 1000 / 2500 个，以及两个节点上 2 万玩具时杀掉一个。在线状态按出厂的 3 分钟写入。每步限时 9.5 分钟；每步的报告和 pprof 剖面写到仓库外的临时目录（`OUT` 可改；剖面可能含密钥，不要外传）。可用内存低于 6 GB（`MIN_FREE_GB`）或系统负载连续超过 14（`MAX_LOAD`）时自动停掉全部容器并退出。`WAIT_QUIET=秒数` 让每步先等别人的容器空闲。它只操作项目名 `aiiot-cluster-test` 的容器；`KEEP=1` 保留已注册的设备。结果见 [容量](capacity.md)。
