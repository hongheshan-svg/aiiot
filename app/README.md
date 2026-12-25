# AIIoT App

家长用来管理孩子的 AI 玩具的 Flutter App，面向 Android 和 iOS。Web 只用于开发时在浏览器里看界面，不发布。

接口契约是 [`../api/openapi/app-v1.yaml`](../api/openapi/app-v1.yaml)。后端完成之前，App 默认连内置的假后端。

## 运行

需要 Flutter 3.50 以上，`flutter` 在 `PATH` 里。

```bash
flutter pub get

# 假后端（默认），不需要任何服务
flutter run -d chrome

# 真后端
flutter run --dart-define=AIIOT_BACKEND=http \
  --dart-define=AIIOT_API_BASE_URL=http://localhost:8080 \
  --dart-define=AIIOT_APP_KEY=demo-app-key
```

| 构建参数 | 默认值 | 说明 |
|---|---|---|
| `AIIOT_BACKEND` | `fake` | `fake` 或 `http` |
| `AIIOT_API_BASE_URL` | `http://localhost:8080` | 协议、主机和端口，不含 `/api/app/v1` |
| `AIIOT_APP_KEY` | `demo-app-key` | 品牌标识，随每个请求发送 |

在 Android 模拟器里访问本机服务用 `http://10.0.2.2:8080`。只有 debug 包允许明文 HTTP；Web 预览连真后端还需要后端放行跨域。

假后端的演示数据：

| 用途 | 值 |
|---|---|
| 手机号登录 | 任意手机号，验证码 `123456`。`13800138000` 已有两个玩具，其他号码是空账号 |
| 邮箱登录 | `demo@example.com` / `demo1234`，与上面是同一个账号 |
| 可绑定的激活码 | `246810`、`135790` |
| 演示错误的激活码 | `000000` 已过期，`111111` 已被绑定，其他视为不存在 |

假后端的数据在内存里，重启 App 后恢复原样；登录状态会保留。

## 检查

```bash
./tool/check.sh          # 格式、静态分析、测试，交付前必须通过
./tool/generate_api.sh   # 契约改动后重新生成模型和客户端，产物要提交
```

`test/core/contract_test.dart` 会核对契约、生成代码和错误文案是否一致：契约新增错误码后，没有重新生成或缺少文案都会失败。

## 架构

```
lib/
├── main.dart
├── app/        启动、路由汇总、主题（theme.dart）、底部标签（sections.dart）
├── core/
│   ├── api/          生成的客户端（generated/）、拦截器、HTTP 调用封装
│   ├── brand/        品牌配置：主题色、名称、功能开关
│   ├── config/       构建参数
│   ├── errors/       ApiException 与按错误码本地化的文案
│   ├── fake/         假后端：所有功能共用的内存状态与示例数据
│   ├── i18n/         文案机制与公用文案
│   ├── paging/       游标分页的列表控制器基类
│   ├── preferences/  用户选的语言和深色模式
│   ├── routing/      全部路径（AppPaths）与路由注册接口
│   ├── session/      会话、安全存储、令牌刷新
│   ├── storage/      键值存储
│   ├── uploads/      头像上传
│   └── widgets/      公用组件
└── features/<功能>/
    ├── <功能>_routes.dart    本功能的路由
    ├── <功能>_strings.dart   本功能的文案
    ├── domain/               仓库接口
    ├── data/                 HTTP 实现、假实现、provider
    └── presentation/         页面、控制器、组件
```

- **数据流**：页面 → 控制器（Riverpod）→ 仓库接口 → HTTP 或假实现，由 `selectBackend` 按构建参数选择。模型直接用契约生成的类，不再另写一份。
- **错误**：仓库只抛 `ApiException`。按 `code` 分支，用 `errorMessage(context, error)` 取文案，不要解析 `detail`。
- **令牌**：请求遇到 401 时刷新一次再重试，同时发生的多个 401 共用一次刷新。刷新被服务器拒绝才结束会话，网络不通不会。假后端走同一套刷新逻辑。
- **会话**：`SessionStore` 是唯一的登录状态来源，路由跟随它跳转，功能代码不需要自己跳到登录页。
- **品牌**：启动时先用上次缓存的品牌（没有则用 `assets/brand/default.json`），随后请求 `GET /brand` 更新。颜色一律取自 `Theme.of(context).colorScheme`，不写死。
- **Material**：从 `package:material_ui/material_ui.dart` 导入；Flutter 自带的 `package:flutter/material.dart` 已弃用，两者的主题不互通。

## 如何新增一个功能

以 `lib/features/devices/` 为例。六个功能的目录、路由、文案文件和 `domain`、`data` 都已经建好，做功能就是把 `presentation/` 里的占位页换成真页面。**只改自己的 `lib/features/<功能>/` 和 `test/features/<功能>/`**；如果发现必须改 `lib/app`、`lib/core`、`pubspec.yaml` 或别的功能，先提出来，不要直接改。

### 1. 放文件

| 内容 | 位置 | 参考 |
|---|---|---|
| 页面、组件 | `presentation/` | `devices_page.dart`、`device_card.dart` |
| 页面的状态 | `presentation/*_controller.dart` | `devices_controller.dart` |
| 仓库接口 | `domain/` | `devices_repository.dart` |
| 仓库实现与 provider | `data/` | `http_…`、`fake_…`、`devices_repository_provider.dart` |

页面类不要取名 `DevicePage`、`AgentPage`、`VoicePage` 等，它们是契约里分页结果的名字。

需要别的功能的数据时，用它 `data/` 里的 provider（例如设备页选角色时读 `agentsRepositoryProvider`）；需要跳到它的页面时用 `AppPaths`。不要导入别的功能的 `presentation/`。

### 2. 注册路由

在 `<功能>_routes.dart` 里加，不用动 `lib/app/router.dart`：

```dart
@override
List<RouteBase> get devicesTab => [
  fullPage('bind', (_) => const BindDevicePage()),
  fullPage(
    ':deviceId',
    (state) => DeviceDetailPage(state.pathParameters['deviceId']!),
  ),
];
```

- `devicesTab`、`agentsTab`、`profileTab` 里的路径相对于各标签；`underDevice` 相对于 `/devices/:deviceId`；`root` 是绝对路径。
- 固定路径写在带参数的路径前面，否则 `bind` 会被当成设备 id。
- 打开下级页面用 `context.go(AppPaths.device(id))`，返回会逐级向上。要取回结果或临时跳到别处，用 `await context.push<String>(AppPaths.pickVoice)`。
- `AppPaths` 已包含全部规划中的页面。功能内部新增的页面，把路径常量写在自己的目录里。

### 3. 加文案

在 `<功能>_strings.dart` 里加三处：抽象类里声明，中文类和英文类里各实现一次。漏掉一种语言会编译不过。带参数的文案写成方法。

```dart
abstract class DevicesStrings {
  String boundTitle(String name);
}
class _DevicesStringsZh extends DevicesStrings {
  @override
  String boundTitle(String name) => '$name 来啦！';
}
```

使用：`DevicesStrings.of(context).boundTitle(device.name)`。“重试”“取消”等通用文案在 `CoreStrings`。

### 4. 仓库：HTTP 与假实现

现有接口已覆盖契约里的全部操作。要加方法时：

1. 在 `domain/` 的接口里声明，返回契约的模型，分页返回 `PageResult<T>`。
2. HTTP 实现：用 `httpCall(() => …)` 包住生成的客户端方法，它会把失败统一成 `ApiException`。创建类操作在 `httpCall` 外面生成 `newIdempotencyKey()`。
3. 假实现：用 `_client.call((backend, account) => …)` 读写共用状态，它负责延迟、鉴权和刷新。出错时抛 `ApiException.known(ErrorCode.xxx, 状态码)`，错误码与状态码以契约的 `x-error-codes` 为准。时间用 `backend.now()`，不要用随机数。

各功能共用一份假数据，所以删掉一个角色后，用到它的设备也会随之变化。

### 5. 写页面

- 列表继承 `PagedNotifier<T>`，得到首屏加载、`loadMore` 和 `refresh`；`build` 里 `ref.watch` 仓库 provider，换账号时会自动重新加载。provider 用 `autoDispose`。
- 改动数据后刷新列表：`ref.read(devicesControllerProvider.notifier).refresh()`。
- 常用组件：`ErrorView`（加载失败）、`MessageView`（空状态）、`BusyButton`、`ContentWidth`（宽屏限宽）、`showError`、`showMessage`、`openWebPage`、`DevBanner`（只在假后端显示的提示）。
- 加载、为空、失败三种状态都要有。

### 6. 测试

放在 `test/features/<功能>/`，参考 `devices_flow_test.dart`：

```dart
final app = Harness();               // 假后端，无延迟，时钟可控
await app.signIn();                  // 演示账号
await app.pumpApp(tester, at: AppPaths.bindDevice);
app.server.outage = const ApiException(ApiException.network);  // 模拟断网
```

`app.backend` 可以直接查看或改动假数据，`app.location` 是当前路径。

各功能目录里的 `navigation_test.dart` 会按界面文字逐个点开本功能的页面。替换占位页后入口文字变了，就同时改自己目录里的这份测试。

完成后运行 `./tool/check.sh`，再用 `flutter run -d chrome` 实际点一遍。

## 平台说明

- **Android**：`flutter build apk --debug`。发布包目前用调试签名，上架前要换。
- **iOS**：需要先安装 CocoaPods。相机、相册的用途说明已写在 `ios/Runner/Info.plist`。

### 为一个品牌出包

名称、Logo、主题色和功能开关由 `GET /brand` 下发，同一份代码只需换 `AIIOT_APP_KEY`。包名和桌面名称在编译时确定，目前只有一个默认包。增加品牌 `acme` 时：

1. Android：在 `android/app/build.gradle.kts` 的 `android {}` 里加

   ```kotlin
   flavorDimensions += "brand"
   productFlavors {
       create("acme") {
           dimension = "brand"
           applicationId = "com.acme.toys"
       }
   }
   ```

   桌面名称放 `android/app/src/acme/res/values/strings.xml` 的 `app_name`，图标放 `android/app/src/acme/res/mipmap-*`。加了 flavor 之后，默认品牌也要建一个，并且每次构建都要指定。
2. iOS：在 Xcode 里复制出 `Debug-acme`、`Release-acme`、`Profile-acme` 三个配置和名为 `acme` 的 scheme，分别设置 `PRODUCT_BUNDLE_IDENTIFIER`；把 `Info.plist` 的 `CFBundleDisplayName` 改为引用一个自定义构建变量，再按配置赋值。
3. 首次启动、还没联网时显示的是 `assets/brand/default.json`，出包前换成该品牌的内容。
4. 构建：`flutter build apk --flavor acme --dart-define=AIIOT_BACKEND=http --dart-define=AIIOT_API_BASE_URL=https://… --dart-define=AIIOT_APP_KEY=…`
