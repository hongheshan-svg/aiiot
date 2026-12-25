# 关系存储

SQLite（单机）与 PostgreSQL（集群）共用一份 ent 表结构，`store.Open` 时自动迁移。

| 目录 | 内容 |
|---|---|
| `schema/` | 表结构，唯一需要手写的部分 |
| `ent/` | 生成的客户端，不要手改 |
| `migrations/` | 两种方言的版本化迁移（内嵌进二进制）与执行器 |
| `tenancy/` | 上下文里的租户 |
| `storetest/` | 给其他包的测试用的临时库 |

## 使用

```go
ctx = tenancy.WithTenant(ctx, tenantID) // 在请求、消息或设备会话的入口设置一次

devices, err := s.Client(ctx).Device.Query().Where(device.Online(true)).All(ctx)

err = s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
	// 用回调给的 ctx 和 c；被调用的函数经 s.Client(ctx) 自动加入同一事务
	return nil
})
```

- 上下文里既没有租户也没有豁免时，读写一律返回 `tenancy.ErrNoScope`。
- 确实要跨租户时用 `tenancy.Bypass(ctx, 原因)`，原因只能取 `tenancy` 包里列出的值；查到租户后立刻用 `WithTenant` 收窄。审计时搜索 `tenancy.Bypass(`。
- 新建时 `tenant_id` 自动填上；豁免状态下必须显式设置。
- 租户内的表互相引用时，外键是 `(tenant_id, x_id)` 复合外键，数据库自己会拒绝跨租户引用（`store.IsBadReference`）。
- 可空引用不会自动置空：删除角色、音色、厂商配置前，先在同一事务里清掉对它的引用。
- SQLite 的事务从一开始就持有唯一的写锁，事务里不要做网络调用。
- 不要绕开生成的客户端写 SQL，那样没有租户过滤。

测试里用 `storetest.New(t)` 取库，`storetest.Tenant(t, s)` 建租户并得到绑定好的上下文；`storetest.Each` 在两种数据库上各跑一遍。

## 改表结构

以下命令都在本目录执行。

1. 改 `schema/`。新表必须带 `scoped()`；不要用某种数据库特有的类型或 SQL。
2. `go generate .` 生成客户端。
3. `go run ./internal/migrategen -name add_device_label` 为两种方言各生成一个迁移。它把已有迁移在空库上重放，再与表结构比较，没有差异就不产生文件。PostgreSQL 用一次性的 Docker 容器，或用 `AIIOT_DEV_POSTGRES_DSN` 指定服务器（会在上面建一个临时库，用完删除）。
4. 读一遍生成的 SQL，尤其是删列、改类型和给已有数据的表加非空列。
5. 跑测试。`TestNoDrift` 会检查迁移结果与表结构是否一致。

已经发布的迁移不能再改，启动时会核对校验和并拒绝；要改就新增一个。确实要手工修改尚未发布的迁移（例如补数据）时，改完用 `go run ./internal/migrategen -rehash` 重算 `atlas.sum`。

**首次发布之前**可以把所有迁移压成一个基线：`go run ./internal/migrategen -reset`。之后已有的开发库会因历史不符而拒绝启动，删掉重建即可。

## 迁移如何执行

所有待执行的迁移和它们的历史记录（表 `schema_migrations`）在同一个事务里提交，要么全部生效，要么都不生效；因此不能使用 `CREATE INDEX CONCURRENTLY` 这类不能放在事务里的语句。多个节点同时启动时依次执行：PostgreSQL 用事务级咨询锁 `pg_advisory_xact_lock`，SQLite 用 `BEGIN IMMEDIATE`。迁移里的方言 SQL 集中在 `migrations/dialect.go`；此外只有 `store.Share`（行共享锁，PostgreSQL 用 `FOR SHARE`，SQLite 本来就只有一个写事务，不加）。

数据库里有程序不认识的更新版本时，程序拒绝启动。这只在启动时检查：滚动升级期间，尚未升级的旧节点会继续在新表结构上运行，但重启就起不来，所以新迁移要与上一版程序兼容（先加列、后删列），并尽快完成升级。

## 测试

```sh
go test -race ./internal/infra/store/...                      # 仅 SQLite
AIIOT_TEST_POSTGRES_DSN='postgres://…' go test -race ./internal/infra/store/...
AIIOT_TEST_DEVICES=1000000 go test -v -run TestQueryPlans ./internal/infra/store   # 百万设备
```
