# aiiot 管理后台

Vue 3 + TypeScript + Vite + Element Plus。默认用内置的假后端作演示；设 `VITE_BACKEND=http` 接真实的管理接口（`/api/admin/v1`）。设计说明见 [`docs/admin-design.md`](../../docs/admin-design.md)。

需要 Node 22.12 以上和 pnpm。下面的命令都在 `web/admin/` 下执行。

## 运行

```sh
pnpm install && pnpm dev
```

打开 <http://localhost:5180/admin/>。登录页列出两个演示账号，点一下即可进入（假后端不校验密码）：

| 账号 | 角色 |
|---|---|
| `platform` | 平台管理员，可切换三个演示租户：全品类、仅工业、刚开通（全空） |
| `admin` | 租户管理员，只看全品类租户 |

假数据放在内存里，刷新页面即还原。

### 查看各种状态

右上角烧瓶图标是演示场景菜单：网络很慢、列表为空、请求失败（第一次失败 / 一直失败）。也可以在地址后面加 `?scenario=slow|empty|error|broken|off`。

其他状态靠预置数据：全品类租户里有超长名称、未激活、停用、离线的设备，一台不应答的电表（`1 号柜 3 路电表`），带无效值和存疑值的电表（`1 号柜 2 路电表`），离线且有排队指令的网关（`华南 3 号泵站网关`），两千多台玩具用于分页；智能插座产品线走通用控制台；“仅工业”租户登录后直接进入工业工作台；“刚开通”租户用来走接入向导。

向导和物模型编辑的结果只在内存里，刷新即丢，所以要在页面内点击跳转去看效果。

## 构建与检查

```sh
pnpm check      # 按锁文件安装、接口类型是否过期、类型检查、lint、单元测试、生产构建
pnpm gen:api    # 契约改了之后重新生成 src/api/http/contract.ts
pnpm build      # 产物在 dist/
pnpm preview    # 本地预览产物
```

部署子路径默认 `/admin/`，构建时用环境变量改：`AIIOT_BASE_PATH=/console/ pnpm build`。资源都是相对引用，只有 `index.html` 里的 `<base href>` 带子路径，Go 服务端挂到别处时改这一个标签即可。服务端要对子路径下的未知地址返回 `index.html`。

## 随服务端发布

`make build`（仓库根目录）用 `VITE_BACKEND=http` 编译控制台到 `internal/api/console/build/site`（不入库），给文本资源生成 `.gz`，再编进 `aiiotd`，由 `api` 角色在 `console.path`（默认 `/admin/`）提供。服务端只认带 `aiiot-backend` 标记的构建，假后端的产物不会被提供；`pnpm build` 的 `dist/` 与它无关。

响应带内容安全策略：脚本只能来自服务自身，不能内联、不能 `eval`；图片和声音另允许 `data:`、`blob:`、`https:` 和对象存储的地址；不允许被嵌入框架；浏览器权限只开麦克风。页面要引入新的外部来源时，改 `internal/api/console`。

## 切换后端

`VITE_BACKEND=fake`（默认）或 `http`。所有数据访问都经过 `src/api/services.ts` 里的接口：

- `src/api/fake/`：内存实现与种子数据。
- `src/api/http/`：管理接口的实现。`contract.ts` 由契约生成，不手改。令牌、权限、指令的处理见 `docs/admin-design.md` 的“接真实后端”。
- `src/api/types.ts`：控制台自己的类型；注释里标了 gap 的字段接口还没有。

接本地服务端：

```sh
AIIOT_API_PROXY=http://127.0.0.1:8080 VITE_BACKEND=http pnpm dev
```

## 设备操作、认领码与 App 展示

- 重置、删除、把设备从持有人手里移走：服务端回 `device.bound` 时，`components/DangerDialog.vue` 说明对方会失去什么，输入设备标识后才带 `confirm` 重发。重置和删除要 `device.reset`、`device.delete` 权限。没有批量删除：确认要逐台输入。
- 批量导入（`views/workspace/ImportDevices.vue`）先用 `dry_run` 预检，整批通过才登记。
- 认领码只在生成它的对话框里出现一次，可下载或打印，关闭即清掉；不写日志和存储。接口查不到某台设备是否已有码。
- 产品的“App 展示”页：`derive/appDisplay.ts` 按服务端的规则推出首页卡片和设备页（规则见 `internal/product/display.go`，两处要一起改）。内置品类自带的图标、颜色、用词、卡片默认值接口没有给出，预览里不体现。图标名的建议列表在 `lib/appIcons.ts`。

## 视觉变量

`src/styles/tokens.css` 是 App 设计变量（`app/lib/core/theme/tokens.dart`）的 CSS 版；随品牌主色变化的部分由 `src/theme/brand.ts` 计算；映射到 Element Plus 的规则在 `src/styles/element.css`。页面里不直接写颜色（拍学机看板的主卡片和图鉴占位图除外）。

图标在 `src/assets/icons/`：大部分复制自 `app/assets/icons/`，`search`、`globe`、`monitor`、`flask`、`camera`、`trash` 是按同样风格补画的。

## 产品线工作台

每类硬件的控制台是 `src/workspaces/<id>/` 下的一个模块，自动发现，外壳、路由和公共页面不用改。契约见 `src/workspaces/types.ts`，设计见 `docs/admin-design.md`。

| 文件 | 内容 |
|---|---|
| `index.ts` | 默认导出 `Workspace`：`id`、`order`、覆盖的品类、图标与颜色、菜单、看板、列表定义、设备页头、总览卡片数字 |
| `messages.ts` | 中英文文案，挂在 `ws.<目录名>` 下；英文按中文做类型约束 |
| `Dashboard.vue` | 看板，属性为 `DashboardProps` |
| `ListCell.vue` | 列表单元格，属性为 `column` 和 `row` |
| `Header.vue` | 设备页头，属性为 `HeaderProps`；`preview` 为真时不能下发任何东西 |

没有模块的品类用 `src/workspaces/generic/`，页面由物模型和展示设置生成（推导规则在 `src/derive/model.ts`）。品类键只允许出现在模块目录和假数据里，`tests/workspaces.test.ts` 会检查。

## 组态画面

代码在 `src/scada/`，设计见 [`docs/scada-design.md`](../../docs/scada-design.md)。编辑画布用 AntV X6，只在编辑器页面里加载；运行器是自己的 SVG 渲染器。假数据在 `src/api/fake/scada.ts` 与 `scadaSeed.ts`。

## 能力面板

设备详情只有一页，页签由 `src/registry/panels.ts` 里的注册表决定。每个面板声明一个条件（`trait`）：产品的某项能力，或由产品和设备推出来的特征（`control`：物模型有可写属性或服务；`connected`：不是下挂设备；`*`：所有设备）。

增加一个面板：

1. 在 `src/panels/` 写组件，属性见 `src/panels/props.ts`。
2. 在 `src/registry/panels.ts` 里 `registerPanel({ id, trait, order, component })`。
3. 在两份文案里加 `panels.<id>`（`src/i18n/locales/`）。
4. 新能力名加到 `src/api/types.ts` 的 `Capability`，并加文案 `capability.<名字>`。

## 文案与语言

公共界面文字在 `src/i18n/locales/`，各产品线的在它自己的 `messages.ts`，英文目录按中文目录做类型约束，缺键编译不过。语言用 BCP 47 标识。新增语言：加一份目录并登记到 `src/i18n/index.ts`。测试会拦住源码里写死的中文。
