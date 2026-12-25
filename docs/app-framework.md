# App 通用框架（服务端）

手机 App 是一个通用框架：每种产品在首页的卡片、设备页、功能入口、用词、图标和颜色各不相同，新产品不需要发新版 App，由服务端的物模型和展示设置画出来；只有需要深度定制的产品（玩具）才用 App 内置模块。接口以 `api/openapi/app-v1.yaml` 为准，本文说明规则。

## 展示设置

存在产品上（`Product.display`），管理接口 `GET` / `PUT /products/{product_id}/display`（整体替换，`{}` 清空）。

| 成员 | 含义 | 不设时 |
|---|---|---|
| `module` | 画这个产品的 App 内置模块名（开放字符串）；App 不认识就用通用页面 | 品类名 |
| `icon` | 图标名 | 品类的默认图标，再不然 `device` |
| `accent_color` | `#RRGGBB` | 品类的默认色，再不然用品牌色（接口给 `null`） |
| `words.thing` / `bind` / `unbind` | 这个东西叫什么、添加和移除它的说法，按 BCP 47 | 品类的内置文案（消息目录） |
| `card` | 首页卡片的属性，至多 3 个，不能是 `json` 型；空数组表示不显示 | `presentation` 里 `list` 的属性，再是 `key` 的，再是品类默认，再是物模型的前几个 |
| `sections` | 设备页分区：标题（按语言）、属性、服务、是否提供趋势 | 按物模型生成“状态”（只读属性）、“控制”（可写属性）、“操作”（服务） |
| `properties.<id>.confirm` | 写之前先问用户 | 品类默认（工业品类为是） |
| `services.<id>.widget` / `confirm` | `button` 或 `form`；调用前先问 | 有参数用 `form` 否则 `button`；品类默认 |

属性的控件提示沿用 `presentation.widget`，不重复存。

- 保存时，引用不存在的属性或服务、引用隐藏服务一律拒绝。物模型之后改了，或设备没有对应工具，多出来的引用在下发时丢掉，不报错，存储里的设置保持原样。隐藏服务永远不到 App。
- 语言：依次取 `Accept-Language`、用户语言、品牌默认语言、英语；每一步先找同一标签，再找同一主语言；都没有时取运营者写的第一种（按标签排序）。
- 租户自定义品类的接缝在 `internal/product/display.go` 的 `displayDefaults`：没有在代码里注册的品类现在按 `generic` 处理。

## 名称与多语言

属性、枚举值、服务的名称，服务说明和参数名，都按请求语言返回。唯一的多语言存放处是展示设置（`properties.<id>.name` / `options`，`services.<id>.name` / `description` / `arguments`）；物模型里的单一字符串 `name` 继续有效。

- 取值顺序：展示设置里的多语言文字 → 物模型里的 `name` → 品类内置（消息目录 `names.<品类>.*`，目前玩具有属性和固件常见工具的中英文）→ 标识本身。
- 没有任何人起过名的服务：`named` 为 `false`，`name` 是标识；App 不放在主要页面上，服务端生成的分区也不收它。
- 参数名写在 `input_schema.properties.<参数>.title`。
- 带 `mcp` 能力的产品，可以给物模型没有声明、设备自己上报的工具起名。
- 固件常见工具的清单来自参考资料里的协议文档和模拟器；固件的通用工具源码不在固定版本的参考里，清单未必完整。

## 首页与历史、告警

- `GET /devices` 每台设备带 `display`（卡片部分）、`values`（卡片属性的最新值与时间）、`active_alarms`、`alarm_severity`、`child_count`，查询次数与设备数无关。分区只在设备详情里给。
- `GET /devices/{id}/history`：一个属性的采样点或分桶，跨度至多 366 天、点数至多 2000、桶数少于 2000。
- `GET /alarms`、`GET /devices/{id}/alarms`：按时间倒序分页。只给码和数值，文字由 App 组织。阈值取规则的当前值，规则删掉后为 `null`。`POST /alarms/{id}/acknowledge` 只有 `owner` 可用，记为 `app:<用户 id>` 并写审计。

## 认领码

预登记设备（工业设备）没有激活码，改用认领码绑定。

- 运维用管理接口（`POST /devices/{id}/claim-code`、`POST /claim-codes`、`DELETE …/claim-code`，需 `device.manage`）或命令 `aiiotd device claim-code <id 或设备号>… [--expires 720h] [--revoke]` 生成和撤销。只显示一次，库里只存 SHA-256。
- 20 个 Crockford base32 字符（100 位熵），按 `XXXXX-XXXXX-XXXXX-XXXXX` 显示；输入不分大小写，连字符和空格可省，`O`→`0`、`I`/`L`→`1`。
- 仍走 `POST /devices/bind`，和激活码共用每个用户的错码次数限制和按地址的限流。错的、用过的、过期的、撤销的、设备已不可认领的，回答相同；设备已有主人则 409，主人不变。
- 一台设备同时只有一个未用的码；生成新码作废旧码。下挂设备和已有主人的设备不能生成。

## 谁能看、能控

只有一处判断：`internal/device/access.go`。

- 直接设备看它自己的绑定；**网关下挂设备只看网关的绑定**，角色与网关相同，它自己身上残留的绑定不起作用。账号必须是 `active`。
- 解绑网关、注销账号、设备移到别的网关，访问立即结束。解绑网关同时删掉下挂设备的影子、最新值状态和遗留绑定，取消待下发指令。移动设备时取消 App 发出的待下发指令并清掉影子里的期望值。
- 历史和过去的告警只从访问开始时算起：绑定时间，下挂设备取绑定时间与挂到该网关时间的较晚者。换过主人或换过网关的设备，之前的数据看不到。
- `owner` 与 `member` 都能写属性、调服务；改名、换角色、解绑重置、升级、确认告警只有 `owner`。明文链路拒绝控制、物模型校验照旧。
- 下挂设备不出现在首页列表，在 `GET /devices/{网关 id}/children`；对它解绑返回 409 `device.bound_through_gateway`。网关的告警数包含下挂设备的。
