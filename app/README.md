# AIIoT App

管理各类联网产品的 Flutter App，面向 Android 和 iOS：AI 玩具、工业网关和仪表，以及任何在服务端定义好物模型的产品。Web 只用于开发时在浏览器里看界面，不发布。

接口契约是 [`../api/openapi/app-v1.yaml`](../api/openapi/app-v1.yaml)，界面规格是 [`../docs/app-design.md`](../docs/app-design.md)。后端完成之前，调试构建默认连内置的假后端；发布构建（`--release`，以及默认就是发布模式的 `flutter build`）默认连真后端。

## 运行

需要 Flutter 3.50 以上，`flutter` 在 `PATH` 里。

```bash
flutter pub get

# 假后端（调试构建的默认值），不需要任何服务
flutter run -d chrome

# 真后端
flutter run --dart-define=AIIOT_BACKEND=http \
  --dart-define=AIIOT_API_BASE_URL=http://localhost:8080 \
  --dart-define=AIIOT_APP_KEY=demo-app-key
```

| 构建参数 | 默认值 | 说明 |
|---|---|---|
| `AIIOT_BACKEND` | 调试 `fake`，发布 `http` | `fake` 或 `http`；发布包要用假后端必须显式写 `fake` |
| `AIIOT_API_BASE_URL` | `http://localhost:8080` | 协议、主机和端口，不含 `/api/app/v1` |
| `AIIOT_APP_KEY` | `demo-app-key` | 品牌标识，随每个请求发送 |
| `AIIOT_HOTSPOT_PREFIX` | 空 | 玩具模块：配网热点名称的前缀，按固件填写；为空时指引里不提名称 |
| `AIIOT_PORTAL_ADDRESS` | `192.168.4.1` | 玩具模块：热点里配网网页的地址 |

在 Android 模拟器里访问本机服务用 `http://10.0.2.2:8080`。Web 预览连真后端还需要后端放行跨域。

## 给局域网里的服务打 APK

手机和运行服务的电脑连同一个 WiFi 时：

```bash
flutter build apk --debug \
  --dart-define=AIIOT_BACKEND=http \
  --dart-define=AIIOT_API_BASE_URL=http://<电脑的局域网地址>:8080 \
  --dart-define=AIIOT_APP_KEY=<品牌的 app_key>
# 产物：build/app/outputs/flutter-apk/app-debug.apk（不要提交）
```

调试包默认连假后端，`AIIOT_BACKEND=http` 不能省。服务端同时要：

- 监听局域网能访问到的地址，并把 `http.public_url`（`AIIOT_HTTP__PUBLIC_URL`）设成 `http://<电脑的局域网地址>:8080`。头像、试听和录音的地址由它拼出来，留着 `127.0.0.1` 时手机打不开。
- 需要短信登录时配置短信通道（联调用演示版加 `AIIOT_SMS__DRIVER=fake`）。
- 要控制经 `ws://` 连接的玩具时，给产品打开 `--allow-plaintext-control`（见 `../docs/quickstart.md`）。

明文 HTTP 的现状：

- 调试包在 `android/app/src/debug/AndroidManifest.xml` 里设了 `usesCleartextTraffic="true"`，局域网 HTTP 可用。
- 发布配置没有设置，Android 默认禁止。这个开关管系统的网络栈（例如 `just_audio` 播放试听和消息录音），不管 Dart 自己的 `dart:io` 请求。联调用调试包即可；**不要**为联调放宽发布配置，正式部署应当用 HTTPS。
- iOS 没有做过局域网明文联调的配置。

假后端的演示数据：

| 用途 | 值 |
|---|---|
| 手机号登录 | 任意手机号，验证码 `123456`。`13800138000` 有两个玩具，`13800138001` 有工业网关和仪表，`13800138002` 每种产品各一台，其他号码是空账号 |
| 邮箱登录 | `demo@example.com` / `demo1234`，与上面是同一个账号 |
| 可绑定的激活码与认领码 | 玩具 `246810`、`135790`；网关 `7Q4KM2X9TDHR3WBN6E8F`，无模块产品 `8AX55CDEFGHJK0123456`，拍照学习机 `975310` |
| 演示错误的激活码 | `000000` 已过期，`111111` 已被绑定，其他视为不存在 |
| 声音与家庭成员 | 演示账号有一个可用、一个制作失败的录制声音；三位成员分别是已录入、未录入、需要重录 |
| 声音制作 | 上传约 8 秒后制作完成 |
| 演示内容审核 | 声音或成员名称里带“违规”会被拒绝 |
| 演示录音失败 | 声音名称或成员称呼里带“噪音”返回环境太吵；成员称呼里带“对不上”返回不是同一个人 |

假后端的数据在内存里，重启 App 后恢复原样；登录状态会保留。

## 检查

```bash
./tool/check.sh          # 格式、静态分析、测试，交付前必须通过
./tool/generate_api.sh   # 契约改动后重新生成模型和客户端，产物要提交
```

### 对真服务端的联调测试

```bash
./tool/live.sh            # 或 ./tool/live.sh <工作目录>
```

脚本从本仓库构建演示版服务端和设备模拟器，在空的数据目录、随机的本机端口上启动，用运维命令建好品牌和产品（玩具、两个带仪表的工业网关、一个没有模块的产品），启动模拟网关，再运行 `test_live/`：用 App 自己的数据层（接口客户端、仓库、控制器，不含界面）按使用顺序走一遍，包括认领、读数、告警与确认、被拒绝和成功的控制。结束时按进程号停掉自己启动的进程，日志和数据留在工作目录。除 Flutter 外还需要 Go、C 工具链、libopus 和 python3。`check.sh` 不跑它，不需要服务端。

因为服务端或契约的问题而失败的检查用 `expectedFailure` 标出，运行时打印 `EXPECTED FAILURE`；问题修好后它会反过来失败，提醒去掉标记。

`test/core/contract_test.dart` 会核对契约、生成代码和错误文案是否一致：契约新增错误码后，没有重新生成或缺少文案都会失败。

```bash
./tool/live_push.sh       # 告警推送的联调，参数同上
```

另起一套服务端（配上演示推送通道），让无界面运行的 App 登记手机、改偏好、认领网关，等模拟电表触发告警、服务端把推送写进 `data/dev-push.jsonl`，再把其中的附带数据交给假推送通道点开，最后静音、取消并退出登录。另需 `sqlite3`。

### 手机上的全自动测试

```sh
./tool/phone.sh                      # 或 ./tool/phone.sh [-s 序列号] [-o 截图目录] [工作目录]
```

用 USB 连一台 Android 手机（已解锁，开发者选项里打开“USB 调试”和“USB 安装”），跑的过程中不需要碰手机。脚本和 `live.sh` 一样起服务端、模拟玩具和模拟网关（公共部分在 `tool/server.sh`），把带测试套件 `integration_test/` 的调试包装到手机上，在真实界面上按使用顺序走完所有流程，每个主要页面截一张中文浅色和英文深色的图（不含状态栏）。任何 Flutter 异常（布局溢出等）都算失败。大约 15 分钟以内。

手机上只动本 App：覆盖安装、清空本 App 的数据、两条 `adb reverse`、跑的时候插着 USB 不熄屏；后两项结束时按原样恢复。锁屏时直接退出。电脑上的辅助程序 `tool/phone_helper.py` 只监听本机，给测试提供短信验证码、激活码、玩具收到的指令，并负责截图、返回键和重启 App。跑完后手机上留着的是测试包，手动打开就是普通 App，但指向已经停掉的服务端，需要重新安装自己的包。

套件在打包时关掉了自动填充（`AIIOT_AUTOFILL=false`），否则系统“保存密码”弹窗会盖住界面；因此自动填充和保存密码不在覆盖范围内。部分系统键盘禁止截屏，对应的截图会跳过。标成“预期失败”的检查是服务端已知的缺口，一旦通过脚本会报失败，提醒去掉标记。

## 架构

```
lib/
├── main.dart
├── app/        启动、路由汇总、主题（theme.dart）、底部标签（sections.dart，首页和我的）、装配模块（modules.dart）
├── core/
│   ├── api/          生成的客户端（generated/）、拦截器、HTTP 调用封装
│   ├── brand/        品牌配置：主题色、名称、功能开关
│   ├── config/       构建参数
│   ├── consent/      首次启动的隐私同意
│   ├── errors/       ApiException 与按错误码本地化的文案
│   ├── fake/         假后端：所有功能共用的内存状态与示例数据
│   ├── i18n/         语言清单、文案机制与公用文案、日期数字格式
│   ├── modules/      产品模块的接口、注册表、出错隔离，以及通用的属性行和设备文案
│   ├── paging/       游标分页的列表控制器基类
│   ├── preferences/  用户选的语言和深色模式
│   ├── recorder/     录音：麦克风、WAV、状态机、回放和共用控件
│   ├── routing/      全部路径（AppPaths）与路由注册接口
│   ├── session/      会话、安全存储、令牌刷新
│   ├── storage/      键值存储
│   ├── theme/        设计令牌与品牌派生色
│   ├── uploads/      头像上传
│   └── widgets/      公用组件
├── features/<功能>/          所有产品共用的功能（账号、设备、告警……）
│   ├── <功能>_routes.dart    本功能的路由
│   ├── <功能>_strings.dart   本功能的文案
│   ├── domain/               仓库接口
│   ├── data/                 HTTP 实现、假实现、provider
│   └── presentation/         页面、控制器、组件
└── modules/<模块>/           一类产品特有的界面
```

依赖方向：`core` ← `features` ← `modules` ← `app`。只有 `app/modules.dart` 导入 `modules/`，共用代码里也不出现产品类别的名字，`test/architecture_test.dart` 会检查。

- **数据流**：页面 → 控制器（Riverpod）→ 仓库接口 → HTTP 或假实现，由 `selectBackend` 按构建参数选择。模型直接用契约生成的类，不再另写一份。
- **错误**：仓库只抛 `ApiException`。按 `code` 分支，用 `errorMessage(context, error)` 取文案，不要解析 `detail`。
- **令牌**：请求遇到 401 时刷新一次再重试，同时发生的多个 401 共用一次刷新。刷新被服务器拒绝才结束会话，网络不通不会。假后端走同一套刷新逻辑。
- **会话**：`SessionStore` 是唯一的登录状态来源，路由跟随它跳转，功能代码不需要自己跳到登录页。
- **品牌**：启动时先用上次缓存的品牌（没有则用 `assets/brand/default.json`），随后请求 `GET /brand` 更新。颜色和字体一律取自 `context.colors`、`context.text`（`core/theme/tokens.dart`），尺寸用同一文件里的常量，不写死。
- **Material**：从 `package:material_ui/material_ui.dart` 导入；Flutter 自带的 `package:flutter/material.dart` 已弃用，两者的主题不互通。
- **隐私同意**：同意当前版本条款之前，路由只显示同意页，除 `GET /brand` 外不发任何请求。版本以品牌的 `terms_version` 为准，它变化时重新确认。
- **图标**：`core/widgets/app_icons.dart` 是唯一知道图标来自哪里的文件（`assets/icons/` 的 SVG，个别用 Material 图标）。页面写 `AppIcon(AppIcons.home)`。
- **国际化**：语言清单只有 `core/i18n/locales.dart` 一处。日期、数字走 `core/i18n/formats.dart`。布局用 start / end，不用 left / right。按钮和标签不能定死宽度。

### 公用组件（`core/widgets/`）

| 文件 | 组件 |
|---|---|
| `app_scaffold.dart` | `AppScaffold`（页面框架）、`SubPageBar`、`BackCircleButton`、`TabHeader`、`SectionHeader`、`StepBars` |
| `buttons.dart` | `AppButton`（主、安静、危险实心、危险浅底、危险文字）、`TextLink`、`RoundIconButton`、`PressScale` |
| `cards.dart` | `AppCard`、`GroupCard`、`ListRow`、`IconCircle`、`UserAvatar`、`NumberedList`、`NoticeCard` |
| `inputs.dart` | `FormCard`、`FormInputRow`、`PasswordInputRow`、`LabeledField`、`FormErrorText`、`HalfWidthFormatter` |
| `controls.dart` | `SegmentedControl`、`AppSwitch`、`AppSlider`、`AppCheckbox`、`RoundCheck`、`CheckRow` |
| `code_input.dart` | `CodeInput` |
| `message_view.dart` | `LoadingView`、`MessageView`、`ErrorView`、`ResultView`、`AppRefresh`、`LoadMoreFooter`、`RetryBanner` |
| `overlays.dart` | `showMessage`、`showError`、`showMessageOn`、`showConfirmDialog`（按钮文字长时传 `stacked`）、`showAppSheet` |
| `legal_links.dart` | `LegalLinks`、`AgreementRow`、`AiNotice` |
| 其他 | `AppIcon`、`BrandMark`、`LanguageSwitch`、`RefreshOnReturn`、`ContentWidth`、`DevBanner`、`openWebPage` |

## 录音

声音复刻和声纹录入共用 `core/recorder/`。用 `record` 包：它在维护，支持 Android、iOS 和 Web，并且能把 PCM 作为数据流交给 App，录音过程中不用写文件。上传格式是 WAV，16 kHz、单声道、16 位（40 秒约 1.3 MB）。

- 录音只放在内存里，上传后或离开页面即丢弃。iOS 回放时系统播放器需要文件，会在 App 的临时目录写一份，用完删除。
- 切到后台、来电、离开页面都会停止录音并丢弃这一段。
- 页面混入 `RecorderHost`，界面用 `ReadingCard` 和 `RecordButtons`。
- 测试用 `test/support/recorder.dart` 里的假麦克风，按需“说”指定时长。

## 产品模块

设备页和首页卡片按服务端下发的 `display`（模块名、图标、强调色、称呼、分区、确认要求）和物模型来画，见 [`../docs/app-framework.md`](../docs/app-framework.md)。

**新产品一般不用发版。** 运营者定义物模型和展示设置即可：`display.module` 不填或 App 不认识时用通用模块，它按分区和属性类型画出读数、开关、滑块、选项、服务按钮和表单、趋势图和告警。

只有需要深度定制时才写模块：

| 模块 | `display.module` | 提供什么 |
|---|---|---|
| `generic` | 其他任何值 | 带读数和告警状态的首页卡片；按分区生成的设备页、子设备、固件 |
| `industrial` | `industrial_gateway`、`industrial_device` | 进行中的告警放在最上面、带质量和时间的读数块、子设备 |
| `toy` | `ai_toy` | 光球、聊天记录、角色与声音、家庭成员、声纹、配网指引、AI 提示 |
| `photo_learning` | `ai_photo_learning` | 收集册和学习记录。**后端还不存在，只在假后端里启用** |

新增一个模块：

1. 在 `lib/modules/<名>/` 里继承 `ProductModule`（`core/modules/product_module.dart`）。一般从 `GenericModule` 继承，只覆盖不一样的部分：`homeCard`（首页有多种产品时用整宽行 `homeRow`，默认同 `homeCard`）、`deviceHeader`、`deviceBody`、`strings`、路由、`accountRows`、`bindingGuide` 等。
2. 模块不能导入别的模块（通用模块除外）；需要的共用能力放 `core/` 或 `features/`。
3. 在 `lib/app/modules.dart` 里加一行。
4. 文案放模块自己的目录，中英两套；测试放 `test/features/products/` 或模块对应目录。

模块的组件出错只影响它自己那一块，页面其余部分照常显示。

## 如何新增一个功能

以 `lib/features/devices/` 为例。页面用上面的公用组件拼，不要另写样式。**只改自己的 `lib/features/<功能>/` 和 `test/features/<功能>/`**；如果发现必须改 `lib/app`、`lib/core`、`pubspec.yaml` 或别的功能，先提出来，不要直接改。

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

在 `<功能>_strings.dart` 里加三处：抽象类里声明，中文类和英文类里各实现一次。漏掉一处会编译不过。带参数的文案写成方法。

增加一种语言：在 `core/i18n/locales.dart` 的清单里加一项，给每个 `Strings` 加一个子类并登记到它的 `all`，再补错误文案；漏掉的由测试指出。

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
- 页面以 `AppScaffold` 为根；子页面用 `SubPageBar`，不用 `AppBar`。常用组件见上表。
- 加载、为空、失败三种状态都要有：`LoadingView`、`MessageView`、`ErrorView`。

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
- **iOS**：需要先安装 CocoaPods。相机、相册、麦克风的用途说明在 `ios/Runner/Info.plist`，中英文版本在 `ios/Runner/{zh-Hans,en}.lproj/InfoPlist.strings`。
- **麦克风权限**：Android 的系统弹窗文字由系统决定，App 在弹窗前用自己的页面说明用途。

### 为一个品牌出包

名称、Logo、主题色和功能开关由 `GET /brand` 下发，同一份代码只需换 `AIIOT_APP_KEY`。主题色只影响 primary 及其派生色，第二色影响玩具强调色，中性色和状态色不变。包名和桌面名称在编译时确定，目前只有一个默认包。增加品牌 `acme` 时：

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
3. 首次启动、还没联网时显示的是 `assets/brand/default.json`，出包前换成该品牌的内容。`terms_version` 要与 `GET /brand` 下发的一致，否则首次启动后会要求再确认一次。
4. 构建：`flutter build apk --flavor acme --dart-define=AIIOT_BACKEND=http --dart-define=AIIOT_API_BASE_URL=https://… --dart-define=AIIOT_APP_KEY=…`
