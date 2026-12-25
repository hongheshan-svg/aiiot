# 静态链接 libopus

产品承诺单一二进制、无运行时依赖，所以分发版本必须把 libopus 静态链接进去。本地开发不受影响：`internal/audio/opus` 只写了 `#cgo pkg-config: opus`，系统装了 libopus 就能编译。静态与否完全由构建环境和链接参数决定，源码里没有构建标签。

## Linux（amd64 / arm64）

```sh
deploy/build/build-static.sh            # 两个架构都做
deploy/build/build-static.sh arm64      # 只做一个
```

需要 Docker（带 buildx）。非本机架构靠模拟运行，会慢一些。

`Dockerfile.static` 的做法：

1. 基于 `golang:1.27-alpine`（musl），从 xiph.org 官方发布包编译 libopus 1.6.1，用 SHA-256 校验，只产出静态库：
   `./configure --disable-shared --enable-static --disable-doc --disable-extra-programs`。
   Alpine 的 `opus-dev` 包里只有 `.so`，没有 `libopus.a`，所以不能直接用。
2. 在目标架构的容器里原生编译（不需要交叉 C 工具链）：

   ```sh
   CGO_ENABLED=1 PKG_CONFIG_PATH=/opt/opus/lib/pkgconfig \
   go test -c -trimpath -tags netgo,osusergo \
     -ldflags '-linkmode external -extldflags "-static"' ./internal/audio/opus
   ```

3. 用 `file` 确认是 `statically linked`，用 `readelf -d` 确认没有任何 `NEEDED`，否则构建失败。（musl 的 `ldd` 对静态二进制报 `Not a valid dynamic program`，这是预期结果。）
4. 把二进制放进 `FROM scratch` 的空镜像（没有 libc，也没有 libopus），脚本在里面实际运行测试。

选 musl 而不是 glibc：glibc 静态链接后，域名解析等 NSS 功能在运行时仍要加载动态库，做不到真正无依赖。

### 用到 cmd/aiiotd

`aiiotd` 导入 audio 之后沿用同样的两个阶段，只把编译命令换成（版本信息的 `-X` 参数与 Makefile 的 `LDFLAGS` 一致）：

```sh
CGO_ENABLED=1 go build -trimpath -tags netgo,osusergo \
  -ldflags "-linkmode external -extldflags '-static' $LDFLAGS" \
  -o /out/aiiotd ./cmd/aiiotd
```

同时需要：

- 构建上下文要包含整个模块：改 `COPY` 指令和 `Dockerfile.static.dockerignore`。
- 运行镜像除二进制外还需要 CA 证书（访问 HTTPS 服务）和时区数据（或编译时加 `-tags timetzdata`）。
- 以上 `aiiotd` 的命令尚未实际验证；目前只验证过音频两个包的测试二进制。

## macOS

```sh
deploy/build/build-macos-static.sh -t ./internal/audio/opus /tmp/opus.test   # 测试二进制
deploy/build/build-macos-static.sh ./cmd/aiiotd bin/aiiotd                   # 命令
```

macOS 不支持完全静态的可执行文件（系统库只能动态链接），这里的目标是除系统库外无依赖。

链接器在同一目录里会优先选 dylib，所以脚本把 `libopus.a` 单独复制到一个目录，生成一个指向它的 `opus.pc`，再通过 `PKG_CONFIG_PATH` 让 cgo 使用。

Go 的构建缓存不把 pkg-config 的输出算进缓存键，因此脚本用自己的 `GOCACHE`，普通构建不会用到它编译出的结果。缓存和上述目录放在 `$(go env GOCACHE)-aiiot-static/<libopus 的摘要>/` 下（可用 `AIIOT_STATIC_CACHE` 改位置），两次运行之间保留，删掉也没关系；换一份 libopus 就换一个子目录。第一次运行要完整编译一遍，会慢一些。最后用 `otool -L` 检查，输出里出现 libopus 就报错。已在 arm64 上验证：只剩 `/usr/lib` 和 `/System/Library` 下的系统库。amd64 的 macOS 未验证。

**分发给别的机器时要指定最低系统版本。** 直接用 Homebrew 的 `libopus.a`，产物只保证能在构建机这样的新系统上运行。应当自己按目标版本编译 libopus，再指给脚本：

```sh
# 在解压后的 opus 源码目录里
MACOSX_DEPLOYMENT_TARGET=13.0 ./configure --prefix="$HOME/opus-13" \
  --disable-shared --enable-static --disable-doc --disable-extra-programs
MACOSX_DEPLOYMENT_TARGET=13.0 make install

# 回到仓库根目录
OPUS_PREFIX="$HOME/opus-13" MACOSX_DEPLOYMENT_TARGET=13.0 \
  deploy/build/build-macos-static.sh ./cmd/aiiotd bin/aiiotd
```

可用 `otool -l <二进制> | grep minos` 查看结果。

## 许可证

libopus 是 BSD 许可。静态链接后分发二进制时，需要随附它的版权声明（源码包里的 `COPYING`）。
