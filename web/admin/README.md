# aiiot 管理后台

Vue 3 + TypeScript + Vite + Element Plus。当前是可点击的原型：数据来自内置的假后端，管理接口（`/api/admin/v1`）还没有。设计说明见 [`docs/admin-design.md`](../../docs/admin-design.md)。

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

其他状态靠预置数据：全品类租户里有超长名称、未激活、停用、离线的设备，一台不应答的电表（`1 号柜 3 路电表`），带无效值和存疑值的电表（`1 号柜 2 路电表`），离线且有排队指令的网关（`华南 3 号泵站网关`），两千多台玩具用于分页。

## 构建与检查

```sh
pnpm check      # 按锁文件安装、类型检查、lint、单元测试、生产构建
pnpm build      # 产物在 dist/
pnpm preview    # 本地预览产物
```

部署子路径默认 `/admin/`，构建时用环境变量改：`AIIOT_BASE_PATH=/console/ pnpm build`。资源都是相对引用，只有 `index.html` 里的 `<base href>` 带子路径，Go 服务端挂到别处时改这一个标签即可。服务端要对子路径下的未知地址返回 `index.html`。

## 切换后端

`VITE_BACKEND=fake`（默认）或 `http`。所有数据访问都经过 `src/api/services.ts` 里的接口：

- `src/api/fake/`：内存实现与种子数据。
- `src/api/http/`：占位实现，能编译，调用即报“还没有实现”。接口就绪后在这里实现，页面不用改。
- `src/api/types.ts`：类型按 `docs/domain-model.md` 写；注释里标了 gap 的字段领域模型还没有。

## 视觉变量

`src/styles/tokens.css` 是 App 设计变量（`app/lib/core/theme/tokens.dart`）的 CSS 版；随品牌主色变化的部分由 `src/theme/brand.ts` 计算；映射到 Element Plus 的规则在 `src/styles/element.css`。页面里不直接写颜色（拍学机图鉴的占位图除外）。

图标在 `src/assets/icons/`：大部分复制自 `app/assets/icons/`，`search`、`globe`、`monitor`、`flask`、`camera`、`trash` 是按同样风格补画的。

## 能力面板

设备详情只有一页，页签由 `src/registry/panels.ts` 里的注册表决定。每个面板声明一个条件（`trait`）：产品的某项能力，或由产品和设备推出来的特征（`control`：物模型有可写属性或服务；`connected`：不是下挂设备；`*`：所有设备）。

增加一个面板：

1. 在 `src/panels/` 写组件，属性见 `src/panels/props.ts`。
2. 在 `src/registry/panels.ts` 里 `registerPanel({ id, trait, order, component })`。
3. 在两份文案里加 `panels.<id>`（`src/i18n/locales/`）。
4. 新能力名加到 `src/api/types.ts` 的 `Capability`，并加文案 `capability.<名字>`。

新品类只需在 `src/registry/categories.ts` 给图标和颜色、在文案里加 `category.<名字>`；没加的按“通用设备”显示，页面照常可用。

## 文案与语言

所有界面文字在 `src/i18n/locales/`，英文目录按中文目录做类型约束，缺键编译不过。语言用 BCP 47 标识。新增语言：加一份目录并登记到 `src/i18n/index.ts`。测试会拦住源码里写死的中文。
