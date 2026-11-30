# 1. 初始化

模块名是 `cex-go`，Go 版本写在 `go.mod`。进程入口是 `cmd/server/main.go`，启动后监听 `:12306`。

## 目录

```text
cmd/server                 装配配置、恢复状态并启动 HTTP
internal/config            环境变量
internal/matching          订单簿、撮合、队列、WAL、账本、演示市商
internal/asset             托管钱包、扫链、跨链桥
internal/auth              Supabase JWT
internal/perpetual         永续账户、持仓、资金费、强平
internal/market            OKX 公共行情
internal/messaging         文件 Outbox 和 RabbitMQ 投递
internal/store             PostgreSQL 迁移
internal/api               HTTP 路由
migrations                 从 cex-learning 复制的 V1 到 V18
web                        React 页面。`npm install` 后 `npm run dev`，打开 `http://127.0.0.1:5173`
contracts                  链上合约。Go 进程不部署、也不发送合约交易
```

`.gitignore` 忽略 `data/`、`*.wal` 和 `.env`。运行时文件都在 `data/`：

| 文件 | 内容 |
| :--- | :--- |
| `data/wal/{SYMBOL}.wal` | 该交易对的下单、撤单、改单 |
| `data/ledger.json` | 现货可用余额、冻结和流水 |
| `data/custody.json` | 三链地址和充值记录，私钥字段只在这个文件里 |
| `data/wallet-aes.key` | 未配置 `WALLET_AES_KEY_BASE64` 时本地生成的 32 字节密钥 |
| `data/bridge.json` | 跨链转账 |
| `data/perpetual.json` | 永续账户、订单、持仓和流水 |
| `data/outbox.json` | 待投递和已确认的事件 |

## 依赖

`go.mod` 里业务代码直接引用下面这些库。金额不用 `float64`，登录只验签不签发，数据库只跑迁移，消息只在配置了地址时投递。

### `github.com/shopspring/decimal`

十进制金额。`float64` 按二进制保存小数，`0.1 + 0.2` 不等于 `0.3`，价格乘数量、冻结和结算会把这种误差放大。`decimal.Decimal` 按十进制做加减乘除和比较，再用 `String()` 写成 `"59368.3"` 这种文本。

现货的委托价、数量、成交量、可用余额和冻结余额都是这个类型。限价单的价格是指针，市价单没有价格时为 `nil`。永续的名义价值、初始保证金、手续费、未实现盈亏和强平价也用它；保证金和手续费向上保留 18 位小数，避免少冻。OKX 行情返回的价格字符串先转成 `Decimal`，再交给做市和标记价。账本、WAL 和永续文件里同样写成十进制字符串，不把二进制浮点落盘。

### `github.com/golang-jwt/jwt/v5`

校验 Supabase 发给前端的 JWT，代码在 `internal/auth/jwt.go`。这个进程不签发登录令牌，浏览器登录仍由 Supabase 完成。

`Authorization: Bearer` 里的令牌用 `jwt.ParseWithClaims` 解析。HS256 用环境变量 `SUPABASE_JWT_HMAC_SECRET` 做共享密钥。RS256 和 ES256 按令牌头里的 `kid` 到 JWKS 取公钥，公钥缓存 10 分钟。库会检查签名和过期时间；签发者 `iss` 只有配置了 `SUPABASE_JWT_ISSUER` 才核对。通过后，声明里的 `sub` 就是站内用户编号。未配置密钥和 JWKS 时，下单、资产、跨链和永续账户接口直接返回 401。

### `github.com/jackc/pgx/v5`

连接 PostgreSQL 并执行 `migrations/` 里的 SQL，代码在 `internal/store/migrate.go`。只有设置了 `DB_URL` 才会连接；地址为空时跳过，撮合和账本照常使用 `data/` 下的文件。

启动时用 `pgx.Connect` 建一条连接，先保证存在 `schema_migrations` 表，再按文件名的数字和字母后缀排序执行尚未记录的脚本，因此 `V9` 在 `V9a` 之前、`V9a` 在 `V10` 之前。一个脚本里可以有多条语句，通过 `conn.PgConn().Exec` 一次读完。执行成功后把版本号写入 `schema_migrations`。运行中的订单、成交和余额不插入这些表。

### `github.com/rabbitmq/amqp091-go`

把发件箱里的事件送到 RabbitMQ，代码在 `internal/messaging/outbox.go`。事件先写入 `data/outbox.json`。只有设置了 `RABBITMQ_URL` 才会拨号；没有地址时事件留在文件里。

连接后声明持久化的 topic 交换机，默认名称是 `cex.events`，并打开发布确认。未发送的事件按路由键逐条发布，正文是 JSON。收到 ack 才把 `sentAt` 写回文件；被 nack 或超时则停在这一条，下次再发。实际发出的路由键是 `order.created.{symbol}`、`trade.created.{symbol}`、`market.depth.{symbol}` 和 `order.canceled.{symbol}`。

### `github.com/decred/dcrd/dcrec/secp256k1/v4`

生成 EVM 和波场托管地址用的 secp256k1 私钥，代码在 `internal/asset/crypto.go`。Solana 地址不用这个库，它使用 Go 标准库的 ed25519。

`GeneratePrivateKey` 得到私钥。EVM 地址取未压缩公钥做 Keccak-256，再取后 20 字节，加上 `0x`。波场地址用同一条曲线，在 20 字节前加 `0x41`，再做 Base58Check。同一把 EVM 私钥同时用于 Sepolia 和 Base Sepolia。私钥生成后立刻用 AES-256-GCM 加密，明文不进 HTTP 响应。这个库不签名、也不发送链上交易。

### `golang.org/x/crypto/sha3`

提供以太坊使用的 Keccak-256。调用的是 `sha3.NewLegacyKeccak256`，不是 NIST 标准的 SHA3-256，两种哈希的结果不同。EVM 地址和波场地址都先对未压缩公钥（去掉第一个字节）做这次哈希。钱包私钥的 AES-GCM 加密使用标准库 `crypto/aes` 和 `crypto/cipher`，不使用这个包。

## 对照

Go 进程替换 `cex-learning` 的 Java 后端。页面在 `web/`，用 React 和 React Router，开发服务器把 `/api` 代理到 `http://127.0.0.1:12306`。合约在 `contracts/`。`ClaimableUSDT.sol` 是测试网上可自助领取的教学 USDT。`contracts/layerzero-oft` 里的 `MyOFT` 是测试网跨链币，在那个目录执行 `forge test`。更细的文件对照见 [初始化.md](初始化.md)。

## 验收

```bash
go test ./...
go run ./cmd/server
curl http://localhost:12306/api/health
```

健康检查返回 `status=UP` 和 `service=cex-go`。
