# cex-go

教学用的加密货币交易所。现货按价格优先、时间优先撮合，余额用十进制字符串记账，不用 `float64`。页面可以看盘口、下限价单、看资产，也可以开永续仓和平仓。登录用 Supabase 签发的 JWT，页面上的按钮走 GitHub。

这个项目收在 [区块链开发学习中心](https://ustbmz.github.io/BlockchainStudy)。

<img src="https://files.seeusercontent.com/2026/11/30/d4pX/trade.png" alt="现货" style="zoom:50%;" />

<img src="https://files.seeusercontent.com/2026/11/30/dQ0e/orders.png" alt="订单" style="zoom:50%;" />

<img src="https://files.seeusercontent.com/2026/11/30/8dQt/assets.png" alt="资产" style="zoom:50%;" />

<img src="https://files.seeusercontent.com/2026/11/30/j5Ol/futures.png" alt="永续" style="zoom:50%;" />

## 仓库里现在有什么

| 路径 | 内容 |
| :--- | :--- |
| `internal/matching` | 订单簿、撮合、每个交易对一个协程、WAL、现货账本。金额用 `shopspring/decimal`。 |
| `web/` | React 页面。开发服务器把 `/api` 代理到 `http://127.0.0.1:12306`。 |
| `contracts/ClaimableUSDT.sol` | 测试网上可自助领取的教学 USDT，用来演示充值。 |
| `contracts/layerzero-oft` | 测试网跨链币 `ytUSDT`。链和链之间销毁再铸造。Go 进程不部署合约，也不发送链上交易。 |
| `登录走查.md` | 2026-12-01 从 GitHub 登录到现货成交、永续开平仓的操作记录。 |

交易对是 `BTC-USDT`、`ETH-USDT`、`SOL-USDT`、`TRX-USDT`、`LINK-USDT`、`USDC-USDT`。

| 页面 | 做什么 |
| :--- | :--- |
| `/trade` | 盘口、最新成交、限价下单 |
| `/orders` | 委托列表，可以撤单 |
| `/assets` | 余额和充值地址。`/solana`、`/tron` 是同一页，按链过滤 |
| `/futures` | 永续开仓、看标记盈亏、平仓。模拟账户和现货 USDT 分开 |
| `/bridge` | 只向接口询价，不发送跨链交易 |

`cmd/server/main.go` 现在只打印 `cex-go` 就退出。[项目笔记](项目笔记.md)第 14 节写的是完整进程的启动顺序。本机 `:12306` 上听着的，是之前编译好的那份程序。

本地打开页面：

```bash
cd web
npm install
npm run dev
```

浏览器打开 `http://localhost:5173`。登录用的环境变量、健康检查，以及当天成交过的数字，写在 `登录走查.md`。

撮合这部分可以单独测：

```bash
go test ./internal/matching
```

运行时文件在 `data/`，包含账本、WAL、充值地址和加密后的私钥。这个目录不进 git。

后端按实现顺序写在 [项目笔记](项目笔记.md)，从订单类型写到启动。
