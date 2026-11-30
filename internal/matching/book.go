// 订单簿：价格优先、时间优先，同一价格按先来先成交。

package matching

import (
	"time"

	"github.com/shopspring/decimal"
)

// OrderBook 是单个交易对的内存撮合簿。买卖盘、订单号和成交都只应由该交易对的引擎协程修改。
type OrderBook struct {
	// symbol 本订单簿所属交易对，创建时已规范成大写。
	symbol string
	// indexType 价格索引的实现，跳表或有序切片，创建后不再改变。
	indexType IndexType
	// orderIDs 已分配的最大订单号，每接受一笔新订单加一。
	orderIDs int64
	// tradeIDs 已分配的最大成交号，每产生一笔成交加一。
	tradeIDs int64
	// sequences 订单进入簿的序号，用于同一价格内的时间优先。
	sequences int64
	// bids 买盘。价格从高到低，同一价格内按先来后到排队。
	bids priceIndex
	// asks 卖盘。价格从低到高，同一价格内按先来后到排队。
	asks priceIndex
	// openOrders 仍挂在簿上的订单，键是内部订单号。
	openOrders map[int64]*Order
	// allOrders 本进程见过的全部订单，包含已成交、已撤销和已拒绝。
	allOrders map[int64]*Order
	// byClient 幂等索引。键是交易对、用户和 clientOrderId，重复提交返回同一笔订单。
	byClient map[string]*Order
	// now 读取当前时间。生产环境是 time.Now，测试可以换掉。
	now func() time.Time
}

// NewOrderBook 创建空订单簿。indexType 为空时使用跳表。买盘按价格从高到低，卖盘从低到高。
func NewOrderBook(symbol string, indexType IndexType) *OrderBook {
	if indexType == "" {
		indexType = IndexSkipList
	}
	return &OrderBook{
		symbol:     normalizeSymbol(symbol),
		indexType:  indexType,
		bids:       newPriceIndex(indexType, reversePrice),
		asks:       newPriceIndex(indexType, naturalPrice),
		openOrders: map[int64]*Order{},
		allOrders:  map[int64]*Order{},
		byClient:   map[string]*Order{},
		now:        time.Now,
	}
}

// Symbol 返回这个订单簿负责的交易对。
func (b *OrderBook) Symbol() string { return b.symbol }

// IndexType 返回价格索引用的是跳表还是有序切片。
func (b *OrderBook) IndexType() IndexType { return b.indexType }

// Submit 接受一笔新订单。相同 clientOrderId 直接返回已有订单，不会再次挂单或再次撮合。
func (b *OrderBook) Submit(request OrderRequest) (MatchResult, error) {
	return b.submit(request, false)
}

// submit 创建订单并撮合。POST_ONLY 会交叉或 FOK 不能全部成交时直接拒绝。replaceExisting 为真时允许改单复用原来的 clientOrderId。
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

// Modify 先撤销未完成订单，再用新价格和新数量重新提交。订单不存在或不属于该用户时返回 false。
func (b *OrderBook) Modify(request ModifyRequest) (MatchResult, bool, error) {
	existing, ok := b.openOrders[request.OrderID]
	if !ok || existing.UserID != request.UserID || existing.Symbol != request.Symbol {
		return MatchResult{}, false, nil
	}
	b.Cancel(request.OrderID)
	replacement, err := NewOrderRequest(
		existing.ClientOrderID,
		existing.UserID,
		existing.Symbol,
		existing.Side,
		existing.Type,
		existing.TimeInForce,
		&request.NewPrice,
		request.NewQuantity,
		existing.AllowExternal,
	)
	if err != nil {
		return MatchResult{}, false, err
	}
	result, err := b.submit(replacement, true)
	if err != nil {
		return MatchResult{}, false, err
	}
	return result, true, nil
}

// Cancel 把未完成订单移出买卖盘，状态改为已撤销。订单不在簿上时返回 false。
func (b *OrderBook) Cancel(orderID int64) (*Order, bool) {
	order, ok := b.openOrders[orderID]
	if !ok {
		return nil, false
	}
	delete(b.openOrders, orderID)
	order.cancel()
	b.removeFromBook(order)
	return order, true
}

// Snapshot 导出买卖盘前 depth 档。每一档的数量是该价格上剩余数量之和。
func (b *OrderBook) Snapshot(depth int) BookSnapshot {
	return BookSnapshot{
		Symbol: b.symbol,
		Bids:   b.levels(b.bids, depth),
		Asks:   b.levels(b.asks, depth),
	}
}

// FindOpen 只在仍挂着的订单里按订单号查找。
func (b *OrderBook) FindOpen(orderID int64) (*Order, bool) {
	order, ok := b.openOrders[orderID]
	return order, ok
}

// Find 在全部历史订单里按订单号查找，包括已经终态的订单。
func (b *OrderBook) Find(orderID int64) (*Order, bool) {
	order, ok := b.allOrders[orderID]
	return order, ok
}

// OrdersForUser 返回该用户在本交易对上的订单，创建时间新的在前。
func (b *OrderBook) OrdersForUser(userID string) []*Order {
	orders := make([]*Order, 0)
	for _, order := range b.byClient {
		if order.UserID == userID {
			orders = append(orders, order)
		}
	}
	sortOrders(orders)
	return orders
}

// FindByClient 用交易对、用户和 clientOrderId 查找已经接受过的订单。
func (b *OrderBook) FindByClient(request OrderRequest) (*Order, bool) {
	order, ok := b.byClient[clientOrderKey(request.Symbol, request.UserID, request.ClientOrderID)]
	return order, ok
}

// match 让吃单与对手盘成交。先比价格，再比时间；成交价取挂单价格，数量取双方剩余的较小值。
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

// crosses 判断吃单能否打到这个挂单价格。市价单总能成交；限价买须大于等于卖价，限价卖须小于等于买价。
func crosses(taker *Order, makerPrice decimal.Decimal) bool {
	if taker.Type == TypeMarket {
		return true
	}
	if taker.Side == SideBuy {
		return taker.price().Cmp(makerPrice) >= 0
	}
	return taker.price().Cmp(makerPrice) <= 0
}

// canCross 看对手盘最优价会不会立刻成交，供只做挂单的 POST_ONLY 决定是否拒绝。
func (b *OrderBook) canCross(taker *Order) bool {
	opposite := b.asks
	if taker.Side == SideSell {
		opposite = b.bids
	}
	price, _, ok := opposite.first()
	if !ok {
		return false
	}
	return crosses(taker, price)
}

// canFullyFill 统计能交叉的对手盘剩余量是否不少于吃单剩余量，供 FOK 决定是否整单拒绝。
func (b *OrderBook) canFullyFill(taker *Order) bool {
	available := decimal.Zero
	opposite := b.asks
	if taker.Side == SideSell {
		opposite = b.bids
	}
	for _, entry := range opposite.entries() {
		if !crosses(taker, entry.price) {
			break
		}
		available = available.Add(entry.level.totalQuantity())
		if available.Cmp(taker.Remaining) >= 0 {
			return true
		}
	}
	return false
}

// addOpenOrder 把未成交的限价单挂到对应方向的价格档，并记入未完成集合。
func (b *OrderBook) addOpenOrder(order *Order) {
	sideBook := b.bids
	if order.Side == SideSell {
		sideBook = b.asks
	}
	sideBook.getOrCreate(order.price()).add(order)
	b.openOrders[order.OrderID] = order
}

// removeFromBook 从价格档里删掉订单。该价格没有剩余订单时，连价格档一起删除。
func (b *OrderBook) removeFromBook(order *Order) {
	sideBook := b.bids
	if order.Side == SideSell {
		sideBook = b.asks
	}
	level := sideBook.get(order.price())
	if level == nil {
		return
	}
	level.remove(order.OrderID)
	if level.isEmpty() {
		sideBook.remove(order.price())
	}
}

// levels 从优到劣取出最多 depth 档行情，数量不为正的档会被跳过。
func (b *OrderBook) levels(sideBook priceIndex, depth int) []BookLevel {
	if depth <= 0 {
		return nil
	}
	levels := make([]BookLevel, 0, depth)
	for _, entry := range sideBook.entries() {
		quantity := entry.level.totalQuantity()
		if quantity.IsPositive() {
			levels = append(levels, BookLevel{Price: entry.price, Quantity: quantity})
			if len(levels) >= depth {
				break
			}
		}
	}
	return levels
}

// sortOrders 把订单按创建时间从新到旧排列，时间相同则订单号大的在前。
func sortOrders(orders []*Order) {
	for i := 1; i < len(orders); i++ {
		item := orders[i]
		j := i
		for j > 0 && newerOrder(item, orders[j-1]) {
			orders[j] = orders[j-1]
			j--
		}
		orders[j] = item
	}
}

// newerOrder 判断 a 是否比 b 更新。创建时间相同则比较订单号。
func newerOrder(a, b *Order) bool {
	if a.CreatedAt.Equal(b.CreatedAt) {
		return a.OrderID > b.OrderID
	}
	return a.CreatedAt.After(b.CreatedAt)
}
