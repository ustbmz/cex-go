# cex-go

教学用的加密货币交易所。现货按价格优先、时间优先撮合，余额用十进制字符串记账，不用 `float64`。页面可以看盘口、下限价单、看资产，也可以开永续仓和平仓。登录用 Supabase 签发的 JWT，页面上的按钮走 GitHub。

![现货](https://files.seeusercontent.com/2026/11/30/d4pX/trade.png)

![订单](https://files.seeusercontent.com/2026/11/30/dQ0e/orders.png)

![资产](https://files.seeusercontent.com/2026/11/30/8dQt/assets.png)

![永续](https://files.seeusercontent.com/2026/11/30/j5Ol/futures.png)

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

`cmd/server/main.go` 现在只打印 `cex-go` 就退出。下面学习笔记第 14 节写的是完整进程的启动顺序。本机 `:12306` 上听着的，是之前编译好的那份程序。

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

# 学习笔记

下面按实现顺序写后端。做完后，上面这些页面接到同一套接口。合约已经在 `contracts/`，这个进程不部署、也不发送合约交易。目录是做完后的样子；仓库里已经落盘的 Go 代码是 `internal/matching`。

金额一律用 `shopspring/decimal`。不要用 `float64` 表示价格、数量和余额。`0.1 + 0.2` 在二进制浮点里不等于 `0.3`，冻结和结算会把这个误差放大。文件里的金额写成十进制字符串，例如 `"59368.3"`。

进程可以在没有数据库、没有 RabbitMQ、没有链节点的情况下启动。这些外部系统只在对应环境变量有值时才启用。

## 目录

```text
cmd/server          读配置，恢复文件，启动 HTTP 和定时任务
internal/config     环境变量
internal/matching   订单簿、撮合、队列、WAL、现货账本、演示做市
internal/market     OKX 公共行情
internal/messaging  Outbox 和 RabbitMQ
internal/store      只执行 SQL 迁移
internal/auth       钱包签名登录，并校验 Supabase JWT
internal/asset      托管钱包、扫链、跨链账本
internal/perpetual  永续账户、资金费、强平
internal/api        全部 HTTP 路由
migrations          V1 到 V18 的 SQL，已在仓库里
```

运行时文件放在 `data/`。这个目录不在仓库里，进程第一次要写文件时自己建。默认目录名是 `data`，可用环境变量 `DATA_DIR` 改掉。不要提交进 git：

| 文件 | 内容 |
| :--- | :--- |
| `data/wal/{SYMBOL}.wal` | 该交易对的下单、撤单、改单 |
| `data/ledger.json` | 现货可用、冻结、流水 |
| `data/custody.json` | 充值地址和充值记录。私钥只以密文出现在这里 |
| `data/wallet-aes.key` | 没配密钥时本地生成的 32 字节 AES 密钥，权限 `0600` |
| `data/bridge.json` | 跨链划转 |
| `data/perpetual.json` | 永续账户、订单、仓位、流水 |
| `data/outbox.json` | 待投递和已确认的事件 |

写这些 JSON 时先写临时文件，再原子替换正式文件。

依赖：

| 库 | 用在哪里 |
| :--- | :--- |
| `github.com/shopspring/decimal` | 全部金额 |
| `github.com/golang-jwt/jwt/v5` | 校验登录令牌，不签发令牌 |
| `github.com/jackc/pgx/v5` | 有 `DB_URL` 时执行迁移 |
| `github.com/rabbitmq/amqp091-go` | 有 `RABBITMQ_URL` 时投递事件 |
| `github.com/decred/dcrd/dcrec/secp256k1/v4` | EVM 和波场私钥 |
| `golang.org/x/crypto/sha3` | 以太坊 Keccak-256，用 `NewLegacyKeccak256`，不是 NIST SHA3 |

Solana 地址用标准库 `crypto/ed25519`。私钥加密用标准库 AES-256-GCM。

默认交易对：`BTC-USDT`、`ETH-USDT`、`SOL-USDT`、`TRX-USDT`、`LINK-USDT`、`USDC-USDT`。交易对一律转成大写。错误响应统一为 `{ "code", "message" }`。

## 1. 订单类型

先把现货订单做成纯数据，不碰余额。

| 类型 | 取值 |
| :--- | :--- |
| 方向 | `BUY`、`SELL` |
| 类型 | `LIMIT`、`MARKET` |
| 时效 | `GTC`、`IOC`、`FOK`、`POST_ONLY` |
| 状态 | `NEW`、`PARTIALLY_FILLED`、`FILLED`、`CANCELED`、`REJECTED` |

类型是下单时怎么定价：

| 名词 | 含义 |
| :--- | :--- |
| `LIMIT` | 限价单。必须带一个正的委托价。只有买价大于等于卖价、或卖价小于等于买价时才成交，成交价用对手挂单的价格。没成交的剩余按时效决定是挂着还是取消。 |
| `MARKET` | 市价单。不能带价格。按当前对手盘从优到劣立刻吃，能吃多少吃多少。 |

时效是没立刻成交完的数量怎么处理：

| 名词 | 含义 |
| :--- | :--- |
| `GTC` | Good Till Cancelled，一直有效。限价单没吃完的剩余挂进订单簿，直到后来成交或被用户撤销。 |
| `IOC` | Immediate Or Cancel，立即成交否则取消。能成交的部分马上成交，剩余改为 `CANCELED`，不挂进订单簿。 |
| `FOK` | Fill Or Kill，全部成交否则取消。对手盘不够把整笔数量吃完时，整单 `REJECTED`，订单簿保持原样。 |
| `POST_ONLY` | 只做挂单。这张单如果会立刻和对手盘成交，就 `REJECTED`，一张都不吃。它只能作为挂单等待别人来吃。 |

状态是这张单现在走到哪一步：

| 名词 | 含义 |
| :--- | :--- |
| `NEW` | 刚接受，还没有成交。 |
| `PARTIALLY_FILLED` | 成交了一部分，还有剩余数量。 |
| `FILLED` | 委托数量全部成交，剩余为 0。 |
| `CANCELED` | 剩余数量被取消。用户撤单、`IOC` 没吃完、市价单盘口不够，都会进入这个状态。已经成交的部分仍然算数。 |
| `REJECTED` | 订单没有进入订单簿。会立刻成交的 `POST_ONLY`，以及不能全部成交的 `FOK`，都是这个状态。 |

限价单必须有正价格，默认 `GTC`。市价单不能带价格，默认 `IOC`。市价单不能用 `POST_ONLY`。数量必须为正。空白的用户、交易对、客户订单号要拒绝。

一笔订单记下：内部订单号、进入簿的序号、客户订单号、用户、交易对、方向、类型、时效、价格、委托数量、剩余数量、状态、创建时间。已成交数量等于委托数量减去剩余数量。

成交记下：成交号、交易对、吃单号、挂单号、吃单方向、价格、数量、时间。成交价用挂单的价格，创建后不再改。

幂等键是 `交易对:用户:客户订单号`。同一个键再次提交，返回原来的订单，不再挂第二笔。

## 2. 订单簿

订单簿是一个交易对上、还没成交完的限价单的排队表。买的人出的价放在一边，卖的人出的价放在另一边。新来的订单先和对面更优的价格成交；对不上的剩余，才按自己的价格排进去等别人来吃。

它只决定谁和谁成交、成交多少、剩下的单排在哪里。余额的冻结和扣减不在这里做。

| 名词 | 含义 |
| :--- | :--- |
| 买盘 | 所有未完成的买单，价格高的排在前面。买一是当前最高的买价。 |
| 卖盘 | 所有未完成的卖单，价格低的排在前面。卖一是当前最低的卖价。 |
| 价格档 | 同一个价格上的那一队订单。先挂进去的排在队首，先被成交。 |
| 挂单 | 已经排在簿里、等待别人来吃的订单，也叫 maker。 |
| 吃单 | 新进来、主动和挂单成交的订单，也叫 taker。成交价用挂单的价格。 |
| 对手盘 | 和自己方向相反的那一边。买单的对手盘是卖盘，卖单的对手盘是买盘。 |
| 盘口 | 某一时刻买盘和卖盘排出来的样子。深度是从买一、卖一开始向外展示多少档。 |

每个交易对在内存里只有一份 `OrderBook`，进程运行期间一直改这一份。`BTC-USDT` 一份，`ETH-USDT` 另一份。一笔新成交不会再生成一本订单簿。能成交的数量从队列里拿走，没成交完的限价单挂进去，撤销则从队列里摘掉。它记的是还没完成的挂单。每一笔成交另写成一条 `Trade`。只追加、不修改旧行的是 WAL。

订单簿不落数据库。重启后按该交易对的 WAL 重放出同一本簿。

| 字段 | 类型 | 存什么 |
| :--- | :--- | :--- |
| `bids` | `priceIndex` | 买盘，价格从高到低 |
| `asks` | `priceIndex` | 卖盘，价格从低到高 |
| `openOrders` | `map[int64]*Order` | 还挂着的订单，键是订单号 |
| `allOrders` | `map[int64]*Order` | 见过的全部订单，含已成交和已撤销 |
| `byClient` | `map[string]*Order` | 幂等索引，键是 `交易对:用户:客户订单号` |
| `orderIDs` | `int64` | 已经分配到的最大订单号 |
| `tradeIDs` | `int64` | 已经分配到的最大成交号 |
| `sequences` | `int64` | 已经分配到的最大入簿序号 |

`openOrders`、`allOrders`、`byClient` 指向同一批 `Order`，不是各存一份。买卖盘再按价格分成档，类型是 `priceLevel`：`queue []*Order` 里下标 0 是最早的挂单，`total` 是这一档还没成交的数量。价格和数量都是 `decimal.Decimal`。

单笔订单 `Order` 记下这些字段：`OrderID`、`Sequence`、`ClientOrderID`、`UserID`、`Symbol`、`Side`、`Type`、`TimeInForce`、`Price`、`Quantity`、`Remaining`、`Status`、`CreatedAt`。`Price` 是 `*decimal.Decimal`，市价单为 `nil`。`Quantity` 是原始委托数量，成交后不减；还没成交的数量在 `Remaining`。

买盘价格从高到低，卖盘从低到高。同一价格一档，档内按先来后到排队。`100.0` 和 `100.00` 是同一档。档位空了就从索引删掉。

`priceIndex` 定义在 `internal/matching/index.go`。名字首字母小写，只在这个包内使用。

`internal/matching/index.go` 第 29–42 行

```go
type priceIndex interface {
	// isEmpty 表示这一侧已经没有价格档。
	isEmpty() bool
	// first 返回当前最优价格和该档订单。
	first() (decimal.Decimal, *priceLevel, bool)
	// get 按价格查找订单档，没有则返回 nil。
	get(decimal.Decimal) *priceLevel
	// getOrCreate 返回该价格的订单档，没有则创建。
	getOrCreate(decimal.Decimal) *priceLevel
	// remove 删除这个价格。
	remove(decimal.Decimal)
	// entries 按从优到劣的顺序列出全部价格档。
	entries() []levelEntry
}
```

订单簿的买盘和卖盘用这个接口：

`internal/matching/book.go` 第 23–26 行

```go
	// bids 买盘。价格从高到低，同一价格内按先来后到排队。
	bids priceIndex
	// asks 卖盘。价格从低到高，同一价格内按先来后到排队。
	asks priceIndex
```

`newPriceIndex` 选出具体实现。`skipList` 是跳表，默认使用，最高 32 层。`orderedIndex` 是有序切片，索引类型为 `RED_BLACK_TREE` 时使用。两种实现排出来的盘口必须一致。

`internal/matching/index.go` 第 125–130 行

```go
func newPriceIndex(kind IndexType, cmp func(a, b decimal.Decimal) int) priceIndex {
	if kind == IndexTree {
		return &orderedIndex{cmp: cmp}
	}
	return newSkipList(cmp)
}
```

订单簿要能：

- 提交、按订单号撤销、改单。改单是先撤再挂，新单排到新价格的队尾。
- 按深度导出盘口。每一档的数量是该价格剩余数量之和。
- 按订单号、客户订单号、用户查询。用户订单按创建时间新的在前。

提交时的撮合规则：

1. 交易对必须和这本簿一致。
2. `POST_ONLY` 会立刻和对手盘成交时，状态改为 `REJECTED`，簿不变。
3. `FOK` 不能全部成交时，状态改为 `REJECTED`，簿不变。
4. 限价买价大于等于卖价、限价卖价小于等于买价才成交。市价单能吃已有档位。
5. 同一档按队列顺序成交。成交数量取双方剩余的较小值。挂单剩余为 0 时离开未完成集合。
6. 吃单还有剩余时：`GTC` 限价单挂入簿；`IOC` 和市价单的剩余改为 `CANCELED`。

`internal/matching/book.go` 第 66–116 行

```go
func (b *OrderBook) submit(request OrderRequest, replaceExisting bool) (MatchResult, error) {
	if b.symbol != request.Symbol {
		return MatchResult{}, errSymbolBookMismatch
	}
	key := clientOrderKey(request.Symbol, request.UserID, request.ClientOrderID)
	if existing, ok := b.byClient[key]; ok && !replaceExisting {
		return MatchResult{Order: existing}, nil
	}

	b.orderIDs++
	b.sequences++
	taker := &Order{
		OrderID:       b.orderIDs,
		Sequence:      b.sequences,
		ClientOrderID: request.ClientOrderID,
		UserID:        request.UserID,
		Symbol:        request.Symbol,
		Side:          request.Side,
		Type:          request.Type,
		TimeInForce:   request.TimeInForce,
		AllowExternal: request.AllowExternal,
		Price:         request.Price,
		Quantity:      request.Quantity,
		Remaining:     request.Quantity,
		Status:        StatusNew,
		CreatedAt:     b.now(),
	}
	b.allOrders[taker.OrderID] = taker
	b.byClient[key] = taker

	if request.TimeInForce == TIFPostOnly && b.canCross(taker) {
		taker.reject()
		return MatchResult{Order: taker}, nil
	}
	if request.TimeInForce == TIFFOK && !b.canFullyFill(taker) {
		taker.reject()
		return MatchResult{Order: taker}, nil
	}

	trades := b.match(taker)
	if taker.Remaining.IsPositive() {
		if taker.Type == TypeLimit && taker.TimeInForce == TIFGTC && !taker.AllowExternal {
			b.addOpenOrder(taker)
			taker.restOnBook()
		} else if taker.AllowExternal && taker.TimeInForce != TIFPostOnly {
			taker.routeExternal()
		} else {
			taker.cancel()
		}
	}
	return MatchResult{Order: taker, Trades: trades}, nil
}
```

`internal/matching/book.go` 第 199–250 行

```go
func (b *OrderBook) match(taker *Order) []Trade {
	trades := make([]Trade, 0)
	opposite := b.asks
	if taker.Side == SideSell {
		opposite = b.bids
	}
	for taker.Remaining.IsPositive() && !opposite.isEmpty() {
		bestPrice, level, ok := opposite.first()
		if !ok || !crosses(taker, bestPrice) {
			break
		}
		for taker.Remaining.IsPositive() && !level.isEmpty() {
			maker := level.peek()
			if maker == nil {
				break
			}
			matched := decimal.Min(taker.Remaining, maker.Remaining)
			maker.fill(matched)
			taker.fill(matched)
			level.decrease(matched)
			b.tradeIDs++
			trades = append(trades, Trade{
				TradeID:      b.tradeIDs,
				Symbol:       b.symbol,
				TakerOrderID: taker.OrderID,
				MakerOrderID: maker.OrderID,
				TakerSide:    taker.Side,
				Price:        maker.price(),
				Quantity:     matched,
				TradedAt:     b.now(),
			})
			if maker.Remaining.IsZero() {
				level.poll()
				delete(b.openOrders, maker.OrderID)
			}
		}
		if level.isEmpty() {
			opposite.remove(bestPrice)
		}
	}
	return trades
}

func crosses(taker *Order, makerPrice decimal.Decimal) bool {
	if taker.Type == TypeMarket {
		return true
	}
	if taker.Side == SideBuy {
		return taker.price().Cmp(makerPrice) >= 0
	}
	return taker.price().Cmp(makerPrice) <= 0
}
```

做市单也走这个簿。提交前把「交给外部交易所」关掉，剩余量留在内部簿或按时效取消。

## 3. 先写日志，再改簿

订单簿只在内存里。日志（WAL，Write-Ahead Log，预写日志）是改簿之前先落盘的命令，路径 `data/wal/{SYMBOL}.wal`。重启按它重放出同一本簿。写盘失败就不动簿。

`Pair.Submit` 的顺序是：先写日志，再改簿，最后才通知外部。重复的客户订单号在写日志之前就返回。

`internal/matching/pair.go` 第 59–79 行

```go
func (p *Pair) Submit(request OrderRequest) (MatchResult, error) {
	request.AllowExternal = false
	if existing, ok := p.book.FindByClient(request); ok {
		return MatchResult{Order: existing}, nil
	}
	if err := p.wal.AppendSubmit(request); err != nil {
		return MatchResult{}, err
	}
	result, err := p.book.submit(request, false)
	if err != nil {
		return MatchResult{}, err
	}
	p.emit(Event{Type: EventAccepted, Order: result.Order})
	for i := range result.Trades {
		trade := result.Trades[i]
		p.remember(trade)
		p.emit(Event{Type: EventTrade, Trade: &trade})
	}
	return result, nil
}
```

文件在交易对启动时打开。`O_CREATE` 是不存在就创建，`O_RDWR` 是可读可写。`Write` 追加这一行，`Sync` 把操作系统缓冲区刷到磁盘，成功后才算留存。

`internal/matching/wal.go` 第 101 行

```go
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
```

每一行是一条 JSON：

`internal/matching/wal.go` 第 154–167 行

```go
func (w *FileWAL) append(line walLine) error {
	w.seq++
	line.Seq = w.seq
	payload, err := json.Marshal(line)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	if _, err := w.file.Write(payload); err != nil {
		return err
	}
	return w.file.Sync()
}
```

| 操作 | 记录 |
| :--- | :--- |
| `SUBMIT` | 下单请求 |
| `CANCEL` | 订单号 |
| `MODIFY` | 新价格和新数量 |

启动时 `NewPair` 读出全部日志，在空簿上按顺序重放。重放只调用订单簿，不调用 `emit`，所以不会再次发出订单接受、成交或撤销。最近成交从重放结果重建，最多 50 笔。某一行 JSON 无法解析时，这个交易对不能启动。

`internal/matching/pair.go` 第 164–178 行

```go
func replay(book *OrderBook, record walRecord) ([]Trade, error) {
	switch record.Op {
	case "SUBMIT":
		result, err := book.submit(record.Request, false)
		return result.Trades, err
	case "CANCEL":
		book.Cancel(record.OrderID)
		return nil, nil
	case "MODIFY":
		result, _, err := book.Modify(record.Modify)
		return result.Trades, err
	default:
		return nil, nil
	}
}
```

没有单独的订单簿快照。重启就是重放这份完整日志。

正常路径是指这次请求刚被处理，不是重启时重放旧日志。簿改完之后发出三种事件：

| 名词 | 含义 |
| :--- | :--- |
| `ORDER_ACCEPTED` | 订单已被接受。限价单挂进簿，或市价、IOC 已经按规则处理完，都会发这一条。 |
| `TRADE_EXECUTED` | 产生了一笔成交。一笔吃单如果连续吃掉多笔挂单，会有多条。 |
| `ORDER_CANCELED` | 挂在簿上的订单被撤销，已经从买卖盘里摘掉。 |

## 4. 一个交易对一个协程

每个交易对一条协程（goroutine，单独跑的执行线）和一条有界队列（长度有上限的通道 channel）。同一本簿串行改，一条做完再做下一条。容量默认 10 万。`100_000` 就是 `100000`，下划线只是分隔符。HTTP 把函数放进队列再等结果。

一个交易对引擎：

`internal/matching/engine.go` 第 98–134 行

```go
// Engine 把同一交易对的命令串行化。队列满时拒绝新命令，而不是阻塞调用方。
type Engine struct {
	// symbol 这个引擎只接受该交易对的命令。
	symbol string
	// queue 有界命令队列。放入失败表示系统忙，而不是等待。
	queue chan engineJob
	// capacity 队列容量，用来计算占用比例。
	capacity int
	// stop 关闭时关闭该通道，通知协程退出。
	stop chan struct{}
	// done 协程退出后关闭，Close 用它等待收尾。
	done chan struct{}
	// mu 保护 running 标记和延迟窗口的锁。
	mu sync.Mutex
	// running 协程是否还在运行。
	running bool
	// latency 最近命令耗时的环形窗口。
	latency latencyWindow
	// started 协程启动时刻。
	started time.Time
	// submitted 已入队命令计数。
	submitted atomic.Int64
	// processed 已执行命令计数。
	processed atomic.Int64
	// rejected 被拒绝命令计数。
	rejected atomic.Int64
	// failed 执行失败命令计数。
	failed atomic.Int64
	// lastFail 最近一次失败的错误文本。
	lastFail atomic.Value
	// lastAt 最近一次执行完成的时间。
	lastAt atomic.Value
	// lastDur 最近一次执行耗时，单位微秒。
	lastDur atomic.Int64
	// maxQueue 观察到的最大队列长度。
	maxQueue atomic.Int64
}
```

`chan` 是通道。`chan struct{}` 只发信号。`sync.Mutex` 是互斥锁。`atomic.Int64` 是可同时加减的计数。`go` 另开一条协程执行 `loop`，`loop` 是 `Engine` 自己的方法。创建时启动：

`internal/matching/engine.go` 第 152–168 行

```go
func NewEngine(symbol string, queueSize int) *Engine {
	if queueSize <= 0 {
		queueSize = 100_000
	}
	engine := &Engine{
		symbol:   normalizeSymbol(symbol),
		queue:    make(chan engineJob, queueSize),
		capacity: queueSize,
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
		running:  true,
		started:  time.Now(),
		latency:  newLatencyWindow(512),
	}
	go engine.loop()
	return engine
}
```

`internal/matching/engine.go` 第 301–317 行

```go
func (e *Engine) loop() {
	defer close(e.done)
	for {
		select {
		case job := <-e.queue:
			e.execute(job)
		case <-e.stop:
			for {
				select {
				case job := <-e.queue:
					e.execute(job)
				default:
					return
				}
			}
		}
	}
}
```

`queue <- job` 是放进队列。`default` 是队列满了不等待，直接拒绝。超时后调用方先返回，协程仍可能做完：

`internal/matching/engine.go` 第 189–209 行

```go
	select {
	case e.queue <- job:
		e.submitted.Add(1)
		if size := int64(len(e.queue)); size > e.maxQueue.Load() {
			e.maxQueue.Store(size)
		}
		e.mu.Unlock()
	default:
		e.mu.Unlock()
		e.rejected.Add(1)
		return nil, ErrQueueFull
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case result := <-resp:
		return result.val, result.err
	case <-timer.C:
		return nil, &CommandTimeoutError{Timeout: timeout}
	}
```

交易对不符、引擎已停、队列已满都立刻拒绝。等待超过 `MATCHING_COMMAND_TIMEOUT_MS`（默认 1500 毫秒）调用方返回超时。冻结先留着，同一个客户订单号重试会拿到原订单。

下单放进这条协程后，先走第 3 节的 `Pair.Submit`，再结算：

`internal/matching/service.go` 第 73–97 行

```go
func (s *Service) Submit(request OrderRequest) (MatchResult, error) {
	rt, err := s.runtime(request.Symbol)
	if err != nil {
		return MatchResult{}, err
	}
	value, err := rt.engine.Call(request.Symbol, s.timeout, func() (any, error) {
		result, err := rt.pair.Submit(request)
		if err != nil {
			return MatchResult{}, err
		}
		if s.ledger != nil {
			if settleErr := s.ledger.Settle(result, rt.pair.Find); settleErr != nil {
				return result, &SettlementError{Cause: settleErr}
			}
		}
		return result, nil
	})
	if err != nil {
		if result, ok := value.(MatchResult); ok {
			return result, err
		}
		return MatchResult{}, err
	}
	return value.(MatchResult), nil
}
```

健康状态：

| 状态 | 条件 |
| :--- | :--- |
| `STOPPED` | 协程已停 |
| `DEGRADED` | 队列占用达到 90%，或 p95 达到 500 毫秒，或最近有失败 |
| `BUSY` | 占用达到 70%，或 p95 达到 100 毫秒 |
| `OK` | 其余情况 |

p95 是最近命令里 95% 都不比这个更慢。占用万分比是「已有条数 ÷ 容量 × 10000」，9000 就是 90%。

`GET /api/matching/engines` 返回每个交易对的队列长度、容量、占用万分比、提交数、处理数、拒绝数、失败数、最近耗时、平均耗时、最大耗时、p50、p95、p99 和健康原因。JSON 字段用 `p50TaskDurationMicros` 这种名字。

六个默认交易对在启动时创建并重放日志。没预先创建的交易对，第一笔命令时再创建。

## 5. 现货账本

账本和订单簿分开。订单簿不碰余额。状态在 `data/ledger.json`。

每个用户每种资产有可用（`Available`，能下单或提走）和冻结（`Frozen`，被订单占住）。`ETH-USDT` 里 `ETH` 是基础资产，`USDT` 是计价资产。操作只有三种：

- 冻结：可用转到冻结。
- 结算：从冻结扣掉本次成交，对手方的可用增加。
- 释放：剩余冻结转回可用。

`internal/matching/ledger.go` 第 13–19 行

```go
type Balance struct {
	Available decimal.Decimal
	Frozen    decimal.Decimal
}
```

冻结多少：

| 订单 | 冻结 |
| :--- | :--- |
| 限价买 | 价格乘数量的计价资产 |
| 市价买 | 按卖盘从低到高吃掉该数量所需的计价资产。盘口不够就拒绝 |
| 卖 | 基础资产数量 |

余额不够就不能撮合。同一个 `用户:客户订单号` 再次冻结直接返回，重试不会扣第二次。

`internal/matching/ledger.go` 第 421–436 行

```go
func reservationAmount(request OrderRequest, marketBuyQuote *decimal.Decimal) (decimal.Decimal, string, error) {
	base, quote, err := splitSymbol(request.Symbol)
	if err != nil {
		return decimal.Decimal{}, "", err
	}
	if request.Side == SideSell {
		return request.Quantity, base, nil
	}
	if request.Type == TypeLimit {
		return request.Price.Mul(request.Quantity), quote, nil
	}
	if marketBuyQuote == nil || !marketBuyQuote.IsPositive() {
		return decimal.Decimal{}, "", fmt.Errorf("market buy has insufficient sell-side liquidity")
	}
	return *marketBuyQuote, quote, nil
}
```

`internal/matching/ledger.go` 第 157–166 行

```go
	key := reservationKey(request.UserID, request.ClientOrderID)
	if _, exists := l.reservations[key]; exists {
		return nil
	}
	account := l.account(request.UserID, asset)
	if account.Available.Cmp(amount) < 0 {
		return fmt.Errorf("insufficient %s available balance", asset)
	}
	account.Available = account.Available.Sub(amount)
	account.Frozen = account.Frozen.Add(amount)
```

每笔成交分别结算吃单（`TAKER`）和挂单（`MAKER`）。限价买按自己的委托价冻结，成交价更优时把差额退回可用。结算键包含交易对、双方客户订单号，以及 `MAKER` 或 `TAKER`。同一个键再结算一次，余额不变。终态的单在这里释放剩余冻结。

`internal/matching/ledger.go` 第 185–211 行

```go
func (l *Ledger) Settle(result MatchResult, find func(int64) (*Order, bool)) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, trade := range result.Trades {
		taker, ok := find(trade.TakerOrderID)
		if !ok {
			return fmt.Errorf("taker order is missing during settlement")
		}
		maker, ok := find(trade.MakerOrderID)
		if !ok {
			return fmt.Errorf("maker order is missing during settlement")
		}
		if err := l.settleOrder(trade, taker, maker, taker, "TAKER"); err != nil {
			return err
		}
		if err := l.settleOrder(trade, taker, maker, maker, "MAKER"); err != nil {
			return err
		}
		if isTerminal(maker.Status) {
			l.release(maker.UserID, maker.ClientOrderID)
		}
	}
	if result.Order != nil && isTerminal(result.Order.Status) {
		l.release(result.Order.UserID, result.Order.ClientOrderID)
	}
	return nil
}
```

`internal/matching/ledger.go` 第 235–237 行

```go
	key := trade.Symbol + ":" + taker.ClientOrderID + ":" + maker.ClientOrderID + ":" + userOrder.ClientOrderID + ":" + role
	if _, done := l.settled[key]; done {
		return nil
	}
```

订单进入终态后释放剩余冻结。`POST_ONLY` 和 `FOK` 被拒绝也是终态，冻结要退回。撤单同样释放剩余冻结。

`internal/matching/ledger.go` 第 320–324 行

```go
	account := l.account(reservation.userID, reservation.asset)
	account.Frozen = account.Frozen.Sub(reservation.remaining)
	account.Available = account.Available.Add(reservation.remaining)
	reservation.remaining = decimal.Zero
	reservation.status = "RELEASED"
```

充值追加 `DEPOSIT` 流水。成交追加结算记录，以及 `TRADE_BASE`、`TRADE_QUOTE` 两条流水。冻结和释放只改可用和冻结，不另写流水。流水和结算记录只追加，不改旧行。`GET /api/account/trading-activity` 把冻结摘要、结算和流水返回给当前用户。

启动时读 `ledger.json`。下单、充值和定时任务里写回。

## 6. 现货和行情接口

这些路径是本进程的接口，默认听在 `:12306`，所以用 `http://127.0.0.1:12306`。`/api/market/tickers` 每次请求当场向 OKX 读一次并直接返回，不写入 `data/`，也不写转发日志。响应里的 `source` 是 `OKX_PUBLIC_SPOT_TICKER`。

匿名可读：

| 方法 | 路径 | 行为 |
| :--- | :--- | :--- |
| `GET` | `/api/health` | `{ "status": "UP", "service": "cex-go" }` |
| `GET` | `/api/market/snapshot?symbol=ETH-USDT&depth=10` | `{ symbol, bids, asks }`，档位是 `{ price, quantity }` 字符串 |
| `GET` | `/api/market/trades?symbol=ETH-USDT&limit=20` | 最近成交，新的在前。字段：`tradeId`、`symbol`、`side`、`price`、`quantity`、`tradedAt`。`side` 是吃单方向 |
| `GET` | `/api/market/tickers?symbols=ETH-USDT,BTC-USDT` | 逐个读 OKX 公共 ticker。某一个失败不要把整页打挂 |
| `GET` | `/api/market/push-config` | 只返回 `websocketUrl` 和 `depthChannel` |
| `GET` | `/api/market/demo-market-maker` | 一个交易对的做市状态 |
| `GET` | `/api/market/demo-market-makers` | 全部做市状态 |
| `GET` | `/api/matching/engines` | 队列统计 |

需要登录：

| 方法 | 路径 | 行为 |
| :--- | :--- | :--- |
| `POST` | `/api/orders` | 冻结后撮合。响应是 `{ order, internalTrades, externalExecutions }` |
| `GET` | `/api/orders?state=ALL` | 当前用户订单。`state` 可以是 `ALL`、`OPEN`、`HISTORY` |
| `POST` | `/api/orders/{orderId}/cancel?symbol=ETH-USDT` | 按订单号撤当前用户的单 |
| `POST` | `/api/orders/client/{clientOrderId}/cancel` | 按客户订单号撤单 |
| `GET` | `/api/account/trading-activity` | 冻结摘要、结算和流水 |

订单 JSON 用字符串表示价格和数量：`orderId`、`clientOrderId`、`userId`、`symbol`、`side`、`type`、`price`、`quantity`、`filledQuantity`、`remainingQuantity`、`status`、`createdAt`。市价单的 `price` 是 `null`。请求里没有 `clientOrderId` 时生成 `web-` 开头的编号。

行情接口只读，不撮合。`POST /api/orders` 的顺序：校验令牌，冻结，进第 4 节的协程，协程里走第 3 节的日志和第 2 节的 `book.submit`，再走第 5 节的 `Settle`，最后写账本。结算失败时保留冻结，返回明确错误。

校验令牌。`internal/api/server.go` 第 214–216 行，判断在第 711–732 行：

```go
userID, ok := s.userID(w, r)
if !ok {
	return
}
```

```go
header := r.Header.Get("Authorization")
token := strings.TrimPrefix(header, "Bearer ")
if token == header || strings.TrimSpace(token) == "" {
	writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", errors.New("login required"))
	return "", false
}
if s.Wallet != nil {
	if address, ok := s.Wallet.Session(strings.TrimSpace(token)); ok {
		return address, true
	}
}
```

冻结成功才撮合。`internal/matching/service.go` 第 308–334 行：

```go
func (ex *Exchange) Submit(request OrderRequest) (MatchResult, error) {
	var marketQuote *decimal.Decimal
	if request.Type == TypeMarket && request.Side == SideBuy {
		snapshot, err := ex.Service.Snapshot(request.Symbol, 1_000)
		if err != nil {
			return MatchResult{}, err
		}
		quote, err := QuoteForMarketBuy(snapshot, request.Quantity)
		if err != nil {
			return MatchResult{}, err
		}
		marketQuote = &quote
	}
	if err := ex.Ledger.Reserve(request, marketQuote); err != nil {
		return MatchResult{}, err
	}
	result, err := ex.Service.Submit(request)
	if err != nil {
		var settled *SettlementError
		var timedOut *CommandTimeoutError
		if !errors.As(err, &settled) && !errors.As(err, &timedOut) {
			_ = ex.Ledger.ReleaseClient(request.UserID, request.ClientOrderID)
		}
		return result, err
	}
	return result, nil
}
```

写回账本。`internal/api/server.go` 第 260–261 行，写入函数在第 746–750 行：

```go
result, err := s.Exchange.Submit(request)
s.persist()
```

```go
func (s *Server) persist() {
	if s.LedgerPath != "" {
		_ = s.Exchange.Ledger.WriteFile(s.LedgerPath)
	}
}
```

跨域要允许前端读取。预检请求直接返回成功。

## 7. OKX 和演示做市

只读 OKX 公共接口 `GET /api/v5/market/ticker?instId=BTC-USDT`，不使用 OKX 交易账户。根地址默认 `https://www.okx.com`，用 `OKX_BASE_URL` 覆盖。`code` 为 `"0"` 且 `data` 非空才算成功。用到的字段是 `last`、`bidPx`、`askPx`、`open24h`、`high24h`、`low24h`、`vol24h`、`volCcy24h`、`ts`。

`internal/market/okx.go` 第 61–69 行

```go
func (c *Client) Ticker(ctx context.Context, instrument string) (Ticker, error) {
	endpoint, err := url.Parse(c.baseURL + "/api/v5/market/ticker")
	if err != nil {
		return Ticker{}, err
	}
	query := endpoint.Query()
	query.Set("instId", instrument)
	endpoint.RawQuery = query.Encode()
```

做市只用其中的 `last`。`cmd/server/main.go` 第 79–85 行：

```go
maker := matching.NewDemoMaker(exchange, symbols, func(symbol string) (decimal.Decimal, error) {
	ticker, err := quotes.Ticker(context.Background(), symbol)
	if err != nil {
		return decimal.Decimal{}, err
	}
	return ticker.LastPrice, nil
})
```

演示做市用户固定为 `market-maker`。启动时如果该用户某种资产可用余额是 0，就存入十亿。每 15 秒一轮：

1. 读该交易对的 OKX 最新价。
2. 撤掉上一轮未完成的做市单。
3. 在最新价两侧各挂 3 档。间距是最新价的 0.1%，每档数量 0.5，时效 `GTC`。
4. 客户订单号带上交易对、方向、档位和轮次。

这些单走第 6 节的 `Exchange.Submit`，进入普通撮合和结算。行情失败时保留上一轮挂单，并把错误写进该交易对的做市状态。

启动补余额。`internal/matching/maker.go` 第 77–91 行：

```go
func (m *DemoMaker) Fund() {
	huge := decimal.RequireFromString("1000000000")
	for _, symbol := range m.symbols {
		base, quote, err := splitSymbol(symbol)
		if err != nil {
			continue
		}
		if m.exchange.Ledger.Balance(m.userID, base).Available.IsZero() {
			_ = m.exchange.Ledger.Deposit(m.userID, base, huge)
		}
		if m.exchange.Ledger.Balance(m.userID, quote).Available.IsZero() {
			_ = m.exchange.Ledger.Deposit(m.userID, quote, huge)
		}
	}
}
```

启动时先挂一轮，之后每 15 秒调用 `Refresh`。`cmd/server/main.go` 第 111–113 行：

```go
go maker.Refresh()
go loop(15*time.Second, func() {
	maker.Refresh()
```

一轮的撤单和挂单。`internal/matching/maker.go` 第 153–181 行。`spread` 是参考价的 0.1%，第 1 档离开参考价 0.1%，第 2 档 0.2%，第 3 档 0.3%。

```go
orders, err := m.exchange.Service.OrdersForUser(m.userID)
if err == nil {
	for _, order := range orders {
		if order.Symbol == symbol && !isTerminal(order.Status) {
			_, _ = m.exchange.Cancel(symbol, order.OrderID)
		}
	}
}
spread := price.Mul(decimal.RequireFromString("0.001"))
resting := 0
for level := 1; level <= m.levels; level++ {
	distance := spread.Mul(decimal.NewFromInt(int64(level)))
	bid := price.Sub(distance)
	ask := price.Add(distance)
	if bid.IsPositive() {
		request, err := LimitBuy(makerID(symbol, "B", level, cycle, m.started), m.userID, symbol, bid, m.size, TIFGTC)
		if err == nil {
			if result, err := m.exchange.Submit(request); err == nil && result.Order != nil && !isTerminal(result.Order.Status) {
				resting++
			}
		}
	}
	request, err := LimitSell(makerID(symbol, "S", level, cycle, m.started), m.userID, symbol, ask, m.size, TIFGTC)
	if err == nil {
		if result, err := m.exchange.Submit(request); err == nil && result.Order != nil && !isTerminal(result.Order.Status) {
			resting++
		}
	}
}
```

客户订单号带上进程启动时的秒数。重启后轮次从 1 再计，不带这个秒数就会撞上日志里已经撤掉的旧单，同一编号直接返回旧单，盘口是空的。`internal/matching/maker.go` 第 188–190 行：

```go
func makerID(symbol, side string, level, cycle int, started int64) string {
	return "mm-" + symbol + "-" + side + "-" + makerItoa(level) + "-" + makerItoa(cycle) + "-" + makerItoa(int(started))
}
```

状态字段：`enabled`、`running`、`symbol`、`source`、`referenceInstrument`、`referencePrice`、`lastQuoteAt`、`lastRefreshAt`、`lastError`、`depthLevels`、`restingOrders`、`cycle`。

`push-config` 只是把 `WUKONGIM_WS_URL` 和 `WUKONGIM_MARKET_DEPTH_CHANNEL` 交给前端。这个进程不实现推送服务器。一笔内部成交除了 `trade.created.{symbol}`，再写一条 `market.depth.{symbol}`，供已有推送系统使用。

## 8. 数据库只建表

这一节只说明这些 SQL 是什么。学习现货撮合不用装数据库，不配也能跑。订单、成交和余额在内存、`data/wal` 和 `data/ledger.json`，不进这些表。`migrations/` 里的 SQL 只在 `DB_URL` 有值时执行，用来建表。

`internal/store/migrate.go` 第 33–36 行

```go
func Apply(ctx context.Context, databaseURL, dir string) error {
	if databaseURL == "" {
		return nil
	}
```

只有 `DB_URL` 有值才连接，例如：

```bash
DB_URL=postgres://postgres:password@localhost:5432/cex?sslmode=disable
```

启动时：

1. 连接 PostgreSQL。
2. 创建 `schema_migrations(version text primary key, applied_at timestamptz)`。
3. 按文件名的数字和字母排序。`V9` 在 `V9a` 之前，`V9a` 在 `V10` 之前。
4. 执行还没记录的整个脚本。一个文件里可以有多条语句。
5. 成功后写入版本号。失败就让进程退出，不能跳过这个版本。

再次启动不能重复执行已记录的脚本。订单、成交和余额的运行数据不插入这些表，它们在内存、WAL 和 `ledger.json`。没配数据库时，下单和撤单仍然成功。

原项目里这些表是业务记录。订单簿仍在内存，靠 WAL 重放。库里存的是用户、现货可用和冻结、现货订单和成交、结算流水、订单事件、充值地址和链上充值、跨链划转，以及永续的合约、账户、订单和仓位。永续的读写都走这些表。这份 Go 代码把对应记录改放到 `data/` 下的文件，是为了不安装数据库也能启动、下单和重启恢复。启动时只建表，不往表里写运行数据。

## 9. Outbox

Outbox（发件箱）是撮合事件的记录，写在 `data/outbox.json`。没配 RabbitMQ（MQ 是消息队列）时就只留在这个文件里，不参与撮合。配了地址才会按这些记录再投递，让别的程序得知订单接受、成交或盘口变了。这个进程只发送，不从队列里取消息。`sentAt` 是收到确认的时间，为空表示还没发出去。重放 WAL 只恢复订单簿，不调用这个发件箱。

`internal/matching/pair.go` 第 40–47 行

```go
for _, record := range records {
	trades, err := replay(book, record)
	if err != nil {
		return nil, err
	}
	for _, trade := range trades {
		pair.remember(trade)
	}
}
```

正常路径在 `cmd/server/main.go` 第 47–57 行写入发件箱：

```go
exchange.Service.SetEventHandler(func(event matching.Event) {
	switch event.Type {
	case matching.EventAccepted:
		_ = outbox.Append("order.created."+event.Order.Symbol, event.Order)
	case matching.EventTrade:
		_ = outbox.Append("trade.created."+event.Trade.Symbol, event.Trade)
		_ = outbox.Append("market.depth."+event.Trade.Symbol, map[string]string{"symbol": event.Trade.Symbol})
	case matching.EventCanceled:
		_ = outbox.Append("order.canceled."+event.Order.Symbol, event.Order)
	}
})
```

| 簿上的事件 | 路由键 |
| :--- | :--- |
| 订单接受 | `order.created.{symbol}` |
| 成交 | `trade.created.{symbol}`，再加 `market.depth.{symbol}` |
| 撤销 | `order.canceled.{symbol}` |

`Append` 只写文件，此时还没对外发布。`internal/messaging/outbox.go` 第 55–69 行：

```go
func (o *Outbox) Append(routingKey string, body any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.next++
	o.events = append(o.events, Event{
		ID:         strconvFormat(o.next),
		RoutingKey: routingKey,
		Body:       payload,
		CreatedAt:  time.Now().UTC(),
	})
	return o.saveLocked()
}
```

`RABBITMQ_URL` 为空时，`PublishOnce` 直接返回，事件留在文件里，下单不受影响。

```go
func (o *Outbox) PublishOnce(ctx context.Context) error {
	if o.rabbit == "" {
		return nil
	}
```

配了地址后，每 15 秒连接一次。`cmd/server/main.go` 第 115 行：

```go
_ = outbox.PublishOnce(ctx)
```

声明持久化 topic 交换机（按路由键分发的交换机），默认名 `cex.events`，可用 `RABBITMQ_EXCHANGE` 改。打开发布确认。ack（确认）之后才写 `sentAt` 并立刻保存文件。nack（拒绝）或超时就停在这一条，下一轮再发。已经有 `sentAt` 的记录不能再发。

`internal/messaging/outbox.go` 第 128–139 行

```go
select {
case confirm := <-confirms:
	if !confirm.Ack {
		return errNack
	}
case <-ctx.Done():
	return ctx.Err()
}
now := time.Now().UTC()
o.mu.Lock()
o.events[index].SentAt = &now
err = o.saveLocked()
```

## 10. 登录

页面上的登录是钱包签名。浏览器请钱包对一段文字做 `personal_sign`。`personal_sign` 是用私钥给这段文字签名，证明你拿着这个地址。这次签名不会转账。服务端从签名还原地址，对上之后把小写地址当作用户编号，发给浏览器一个登录凭证。请求头是 `Authorization: Bearer <凭证>`。凭证只在内存里，重启进程后要重新签名。同一段文字用过就作废，5 分钟内有效，凭证 24 小时内有效。

待签名的文字。`internal/auth/wallet.go` 第 53 行：

```go
message := fmt.Sprintf("登录 CEX\n\n我确认用这个地址登录。这次签名不会转账。\n地址: %s\n随机数: %s", address, hex.EncodeToString(nonce))
```

从签名还原地址。`internal/auth/wallet.go` 第 135–144 行：

```go
compact := make([]byte, 65)
compact[0] = 27 + recovery
copy(compact[1:], raw[:64])
public, _, err := ecdsa.RecoverCompact(compact, personalHash(message))
if err != nil {
	return "", err
}
uncompressed := public.SerializeUncompressed()
hash := keccak256(uncompressed[1:])
return "0x" + hex.EncodeToString(hash[12:]), nil
```

还认 Supabase 的 JWT。这个进程不签发 JWT。配了密钥时，粘贴的令牌仍然按下面的方式校验。没配时，没有钱包登录凭证的请求返回 401。`market-maker` 是进程内部的做市账户，不是登录用户。

| 算法 | 密钥 |
| :--- | :--- |
| HS256 | `SUPABASE_JWT_HMAC_SECRET`，给本地测试 |
| RS256、ES256 | `SUPABASE_JWKS_URL` 的公钥，按 `kid` 缓存 10 分钟 |

JWT（JSON Web Token）是另一种登录凭证。签发方是 Supabase，不是这个 Go 进程。`sub` 是令牌里的用户编号，通过后就用它。`iss` 是签发者，只有配置了 `SUPABASE_JWT_ISSUER` 才核对。`cex-go` 里的 `SignedString` 只在测试里造假令牌。

HS256 用共享密钥签名。RS256、ES256 用私钥签名，这里用 JWKS（公钥列表）里的公钥来验。`kid` 是这条公钥的编号，缓存 10 分钟。

签发者、JWKS、HMAC 密钥都空时，受保护接口返回 401。日志和响应里不能出现 HMAC 密钥或原始令牌。

先认钱包凭证，再认 JWT。`internal/api/server.go` 第 711–732 行：

```go
func (s *Server) userID(w http.ResponseWriter, r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	token := strings.TrimPrefix(header, "Bearer ")
	if token == header || strings.TrimSpace(token) == "" {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", errors.New("login required"))
		return "", false
	}
	if s.Wallet != nil {
		if address, ok := s.Wallet.Session(strings.TrimSpace(token)); ok {
			return address, true
		}
	}
	if s.Auth == nil || !s.Auth.Enabled() {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", errors.New("login required"))
		return "", false
	}
	user, err := s.Auth.Verify(token)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", err)
		return "", false
	}
	return user.ID, true
}
```

签名、过期和 `sub`。`internal/auth/jwt.go` 第 64–98 行：

```go
func (v *Verifier) Verify(token string) (User, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return User{}, errors.New("missing bearer token")
	}
	claims := jwt.MapClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(token *jwt.Token) (any, error) {
		switch token.Method.(type) {
		case *jwt.SigningMethodHMAC:
			if len(v.hmacSecret) == 0 {
				return nil, errors.New("hmac tokens are not configured")
			}
			return v.hmacSecret, nil
		case *jwt.SigningMethodRSA, *jwt.SigningMethodECDSA:
			kid, _ := token.Header["kid"].(string)
			return v.lookup(kid)
		default:
			return nil, fmt.Errorf("unsupported signing method %s", token.Method.Alg())
		}
	})
	if err != nil || !parsed.Valid {
		if err == nil {
			err = errors.New("token is not valid")
		}
		return User{}, err
	}
	if v.issuer != "" && claims["iss"] != v.issuer {
		return User{}, errors.New("token issuer is not accepted")
	}
	sub, _ := claims["sub"].(string)
	if strings.TrimSpace(sub) == "" {
		return User{}, errors.New("token subject is missing")
	}
	email, _ := claims["email"].(string)
	return User{ID: sub, Email: email}, nil
}
```

`GET /api/auth/config` 只返回 `{ supabaseUrl, publishableKey }`，给浏览器去登录，不含密钥。`internal/api/server.go` 第 408–410 行：

```go
func (s *Server) authConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.AuthConfig)
}
```

还要登录的接口：现货下单、查单、撤单、资金流水、全部 `/api/assets/*`、全部 `/api/bridge/*`，以及永续的账户、订单、成交、流水和持仓历史。

匿名的还有 `GET /api/perpetual/contracts` 和 `GET /api/perpetual/ticker`。

## 11. 三链充值地址

这是当前用户在测试网上的收款地址：以太坊 Sepolia、Base Sepolia、Solana Devnet、Tron Nile。链上把测试币打到这个地址，扫描到了才给站内余额加上。这个进程不发行这些币。水龙头接口固定返回 409。不想等链上到账时，用模拟充值直接加余额。

`internal/api/server.go` 第 583–588 行

```go
func (s *Server) faucet(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.userID(w, r); !ok {
		return
	}
	writeError(w, http.StatusConflict, "FAUCET_NOT_CONFIGURED", errors.New("faucet contract is not configured"))
}
```

`POST /api/assets/wallets/bootstrap` 为当前用户补齐地址。已经有的链不能重新生成。

| 链 | 网络 | 密钥 | 地址 |
| :--- | :--- | :--- | :--- |
| `EVM` | `SEPOLIA` 和 `BASE_SEPOLIA` | secp256k1 | 两个网络共用一个 `0x` 地址。地址是未压缩公钥 Keccak-256 的后 20 字节 |
| `SOLANA` | `DEVNET` | ed25519 | 公钥的 Base58 |
| `TRON` | `NILE` | secp256k1 | 20 字节前加 `0x41`，再做 Base58Check |

私钥立刻用 AES-256-GCM 加密。文件里保存密文、12 字节 nonce 和密钥版本。HTTP 结构体不要带这些字段。密钥优先用 `WALLET_AES_KEY_BASE64`；没有就读写 `data/wallet-aes.key`。

`GET /api/assets/wallets` 返回：由用户字符串稳定算出的数字 `userId`、各链地址、资产的可用和冻结。`SOL` 展示在 Solana，`TRX` 展示在 Tron，其余默认展示在 EVM Sepolia。

入账的幂等键是 `链|交易哈希|日志序号`。见过的键不能再加余额。

| 来源 | 入账 |
| :--- | :--- |
| `POST /api/assets/deposits/simulate` | 请求里的资产和数量 |
| EVM `eth_getLogs` | 只认 ERC20 `Transfer`，收款方是托管地址。数量按 6 位小数记成 `USDT`。用大整数解析，不要先塞进 `int64` |
| Solana 签名和交易 | 该地址增加的 lamports 换成 `SOL` |
| Tron 账户交易 | `TransferContract` 的 sun 换成 `TRX` |

EVM 要 12 个确认才记为已入账，Solana 和 Tron 要 1 个。扫描失败不能推进游标。单轮 EVM 最多前进 2000 个区块。只有 `CHAIN_SCANNER_ENABLED=true` 时，每 5 秒扫一次。原生 ETH 不在这次扫描里，用模拟充值接口入账。

## 12. 跨链账本

这里只改内部的 `YTUSDT` 余额，不签名，也不发送 LayerZero 交易。记录在 `data/bridge.json`。

四条网络：

| 链 | 网络 | endpoint |
| :--- | :--- | :--- |
| `EVM` | `SEPOLIA` | `40161` |
| `EVM` | `BASE_SEPOLIA` | `40245` |
| `SOLANA` | `DEVNET` | `40168` |
| `TRON` | `SHASTA` | `40420` |

任意两个不同网络组成一条 `YTUSDT` 路径。数量范围 `0.1` 到 `1000`。两侧合约地址都配置了，路径才是 `ACTIVE`，否则是 `PENDING`。环境变量是 `LAYERZERO_OFT_SEPOLIA`、`LAYERZERO_OFT_BASE_SEPOLIA`、`LAYERZERO_OFT_SOLANA_DEVNET`、`LAYERZERO_OFT_TRON_SHASTA`。

| 方法 | 路径 | 行为 |
| :--- | :--- | :--- |
| `GET` | `/api/bridge/routes` | 全部路径 |
| `GET` | `/api/bridge/deployments` | 四个网络的合约地址和状态 |
| `GET` | `/api/bridge/transfers` | 当前用户的划转，新的在前 |
| `POST` | `/api/bridge/quote` | 算手续费和到账数量，不扣款 |
| `POST` | `/api/bridge/transfers` | 路径必须 `ACTIVE`。扣源侧可用余额，状态 `CREATED` |
| `POST` | `/api/bridge/faucet/sepolia` | 固定 409，`faucet contract is not configured` |

金额最多 6 位小数。手续费等于固定费加金额乘费率，向上取整到 6 位。到账金额向下取整，必须为正。同一个客户划转号再次提交返回原记录，不能扣第二次。

到账确认只能按划转编号、客户编号或已有消息编号找到那一笔 `CREATED` 记录，把到账数量加回 `YTUSDT`。不能在找不到编号时随便完成第一笔未完成划转。同一编号再确认一次不能加第二次。余额不足要在扣款前失败，不能留下半笔划转。

## 13. 永续

永续账户和现货账本分开。永续扣款不能改现货余额。状态在 `data/perpetual.json`，进程内一把锁串行修改。

合约参数：

| 合约 | 最大杠杆 | 维持保证金率 | taker 费率 | 资金费率 |
| :--- | :--- | :--- | :--- | :--- |
| `BTC-USDT-SWAP` | 100 | `0.005` | `0.0005` | `0.0001` |
| `ETH-USDT-SWAP` | 100 | `0.005` | `0.0005` | `0.0001` |
| `SOL-USDT-SWAP` | 50 | `0.01` | `0.0005` | `0.0001` |
| `TRX-USDT-SWAP` | 25 | `0.02` | `0.0005` | `0.0001` |
| `LINK-USDT-SWAP` | 50 | `0.01` | `0.0005` | `0.0001` |

标记价用 OKX 永续 ticker 的最新价。读失败或价格不是正数，就当作没有标记价。

名义价值等于价格乘数量。初始保证金等于名义价值除以杠杆，向上保留 18 位。手续费同样向上保留 18 位。多仓浮动盈亏是 `(标记价 - 开仓价) × 数量`，空仓相反。逐仓权益等于隔离保证金加浮动盈亏。权益小于等于名义价值乘维持保证金率时强平。

方向：

| 操作 | `BUY` | `SELL` |
| :--- | :--- | :--- |
| `OPEN` | `LONG` | `SHORT` |
| `CLOSE` | `SHORT` | `LONG` |

市价单不带价格，时效改成 `IOC`，按标记价成交。没有标记价就拒绝，不能用 0 去成交。限价单可以 `GTC` 或 `IOC`，成交价用委托价。买单在标记价小于等于委托价时成交，卖单在标记价大于等于委托价时成交。没有标记价时，限价单可以先挂着。

同一个客户订单号再次提交返回原订单。开仓冻结初始保证金，再按委托价冻一笔手续费。平仓冻结仓位数量，超过可平数量就拒绝。

第一次见到某用户时创建合约账户。`PERPETUAL_INITIAL_DEMO_BALANCE` 默认 `100000`，记一笔演示入金。正式环境设为 `0`。

每 2 秒做三件事：

- 成交已经穿过标记价的限价单。
- 资金费窗口 8 小时。开仓所在的那个窗口不收费。之后每个窗口只记一条 `FUNDING_FEE`。费率为正时，多仓支付、空仓收取。
- 权益不够维持保证金时，按标记价把剩余仓位平掉，历史状态记为 `LIQUIDATED`。

接口里的价格、保证金、盈亏输出 JSON 数字，不要输出成字符串。前端把这些字段声明成 `number`。

| 方法 | 路径 | 登录 |
| :--- | :--- | :--- |
| `GET` | `/api/perpetual/contracts` | 否 |
| `GET` | `/api/perpetual/ticker?symbol=BTC-USDT-SWAP` | 否 |
| `GET` | `/api/perpetual/account` | 是 |
| `GET` | `/api/perpetual/orders` | 是 |
| `POST` | `/api/perpetual/orders` | 是 |
| `POST` | `/api/perpetual/orders/{orderId}/cancel` | 是 |
| `GET` | `/api/perpetual/fills` | 是 |
| `GET` | `/api/perpetual/positions/history` | 是 |
| `GET` | `/api/perpetual/ledger` | 是 |

没有标记价时，合约接口仍返回合约，并把错误说明成标记价不可用。

## 14. 启动

`cmd/server` 按这个顺序装配：

1. 读环境变量。
2. 有 `DB_URL` 就执行迁移。
3. 创建撮合和账本，读 `data/ledger.json`。
4. 打开 `data/outbox.json`，把订单接受、成交、撤销写进去。
5. 启动六个交易对，各自重放 WAL。
6. 打开钱包密钥、`custody.json`、`bridge.json`。
7. 创建 OKX 客户端，读 `data/perpetual.json`。
8. 给演示做市账户补余额。
9. 监听 `ADDR`，默认 `:12306`。

`internal/config/config.go` 第 70 行

```go
Addr: env("ADDR", ":12306"),
```

`cmd/server/main.go` 第 94–99 行

```go
httpServer := &http.Server{Addr: cfg.Addr, Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second}
go func() {
	log.Printf("cex-go listening on %s", cfg.Addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}()
```

后台循环：

| 间隔 | 工作 |
| :--- | :--- |
| 2 秒 | 永续成交、资金费、强平 |
| 5 秒 | 扫描开关打开时扫三链，并保存现货账本 |
| 15 秒 | 刷新做市报价，保存现货账本，投递 Outbox |

收到中断信号后先停 HTTP，再写一次账本，然后关掉交易对协程。

没配数据库、RabbitMQ、链节点或 Supabase 时，对应功能停用，其余继续工作。OKX 连不上时，做市保留上一轮，永续不产生新的市价成交。

## 15. 做到哪一步算完成

```bash
go test ./...
go run ./cmd/server
curl http://localhost:12306/api/health
```

下面这些行为都要成立：

- 限价单没有对手价时挂在簿上。买盘从高到低，卖盘从低到高。同价先来先成交。
- 同一个客户订单号不会挂出两笔，也不会冻结两次。
- 市价剩余取消。`IOC` 不入簿。`FOK` 和会立刻成交的 `POST_ONLY` 不改簿，冻结退回。
- 撤掉的挂单不能再被后来的吃单成交。
- 跳表和有序切片走出相同的盘口。
- 关掉进程再打开，挂单、撤单和改单都还在。已撤销的单不回到深度。重放不新增 Outbox 记录。
- 限价买成交后双方余额正确。同一笔成交结算两次，余额不变。
- 没登录时下单返回 401。配了 HMAC 密钥后，合法令牌可以模拟充值并下单。
- 两次开通钱包不会更换地址。接口 JSON 里没有私钥。同一笔充值只加一次余额。扫描失败时游标不动。
- 跨链重复提交只扣一次。按消息编号到账一次后，再确认不会加第二次。没配合约地址时不能提交。水龙头接口返回 409。
- 永续：10 倍杠杆下，名义价值 `64000 × 0.001` 的初始保证金是 `6.4`。开仓所在资金费窗口不收费，过后的窗口只收一条。没有标记价时市价单被拒绝。标记价不利到维持保证金以下时，历史状态是 `LIQUIDATED`。
