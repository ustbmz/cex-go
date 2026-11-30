// 订单簿、日志、结算和并发挂单的行为测试。

package matching

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/shopspring/decimal"
)

// TestLimitOrderRestsWhenItDoesNotCross 确认没有对手价时，限价单会挂在簿上。
func TestLimitOrderRestsWhenItDoesNotCross(t *testing.T) {
	pair := newTestPair(t, "ETH-USDT")
	result := mustSubmit(t, pair, mustLimitBuy(t, "bid-1", "alice", "ETH-USDT", "3000", "2", TIFGTC))
	if result.Order.Status != StatusNew || len(result.Trades) != 0 {
		t.Fatalf("status=%s trades=%d", result.Order.Status, len(result.Trades))
	}
	snapshot := pair.Snapshot(10)
	if len(snapshot.Bids) != 1 || !snapshot.Bids[0].Price.Equal(d("3000")) || !snapshot.Bids[0].Quantity.Equal(d("2")) {
		t.Fatalf("bids=%v", snapshot.Bids)
	}
}

// TestDuplicateClientOrderIDDoesNotRestTwice 确认同一个 clientOrderId 不会在簿上挂出两笔订单。
func TestDuplicateClientOrderIDDoesNotRestTwice(t *testing.T) {
	pair := newTestPair(t, "ETH-USDT")
	request := mustLimitBuy(t, "client-1", "alice", "ETH-USDT", "3000", "2", TIFGTC)
	first := mustSubmit(t, pair, request)
	duplicate := mustSubmit(t, pair, request)
	if first.Order.OrderID != duplicate.Order.OrderID || len(duplicate.Trades) != 0 {
		t.Fatalf("duplicate created another order")
	}
	if !pair.Snapshot(10).Bids[0].Quantity.Equal(d("2")) {
		t.Fatalf("quantity changed")
	}
}

// TestDuplicateClientOrderIDDoesNotPublishAcceptedEventTwice 确认重复提交不会再次发出订单接受事件。
func TestDuplicateClientOrderIDDoesNotPublishAcceptedEventTwice(t *testing.T) {
	var events []Event
	pair, err := NewPair("ETH-USDT", PairConfig{OnEvent: func(event Event) { events = append(events, event) }})
	if err != nil {
		t.Fatal(err)
	}
	request := mustLimitBuy(t, "client-1", "alice", "ETH-USDT", "3000", "2", TIFGTC)
	mustSubmit(t, pair, request)
	mustSubmit(t, pair, request)
	if len(events) != 1 || events[0].Type != EventAccepted {
		t.Fatalf("events=%d", len(events))
	}
}

// TestMatchesByPriceThenTimePriority 确认先吃更优价格，同一价格再吃更早的挂单。
func TestMatchesByPriceThenTimePriority(t *testing.T) {
	pair := newTestPair(t, "BTC-USDT")
	firstAsk := mustSubmit(t, pair, mustLimitSell(t, "ask-1", "alice", "BTC-USDT", "100", "1", TIFGTC))
	secondAsk := mustSubmit(t, pair, mustLimitSell(t, "ask-2", "bob", "BTC-USDT", "99", "1", TIFGTC))
	thirdAsk := mustSubmit(t, pair, mustLimitSell(t, "ask-3", "carol", "BTC-USDT", "99", "1", TIFGTC))
	buy := mustSubmit(t, pair, mustLimitBuy(t, "bid-1", "dave", "BTC-USDT", "101", "2.5", TIFGTC))

	if buy.Order.Status != StatusFilled || len(buy.Trades) != 3 {
		t.Fatalf("status=%s trades=%d", buy.Order.Status, len(buy.Trades))
	}
	if buy.Trades[0].MakerOrderID != secondAsk.Order.OrderID || buy.Trades[1].MakerOrderID != thirdAsk.Order.OrderID || buy.Trades[2].MakerOrderID != firstAsk.Order.OrderID {
		t.Fatalf("maker order was not price-time priority")
	}
	if !buy.Trades[0].Price.Equal(d("99")) || !buy.Trades[2].Price.Equal(d("100")) {
		t.Fatalf("trade prices=%s %s", buy.Trades[0].Price, buy.Trades[2].Price)
	}
	if !firstAsk.Order.Remaining.Equal(d("0.5")) {
		t.Fatalf("maker remaining=%s", firstAsk.Order.Remaining)
	}
}

// TestMarketIOCFOKAndPostOnly 覆盖市价、立即成交否则取消、全部成交否则取消，以及只做挂单被拒绝。
func TestMarketIOCFOKAndPostOnly(t *testing.T) {
	market := newTestPair(t, "DOGE-USDT")
	mustSubmit(t, market, mustLimitSell(t, "ask-1", "alice", "DOGE-USDT", "1.00", "100", TIFGTC))
	buy := mustSubmit(t, market, mustMarketBuy(t, "market-1", "bob", "DOGE-USDT", "120"))
	if buy.Order.Status != StatusCanceled || !buy.Order.Remaining.Equal(d("20")) || len(buy.Trades) != 1 || len(market.Snapshot(10).Asks) != 0 {
		t.Fatalf("market order status=%s remaining=%s", buy.Order.Status, buy.Order.Remaining)
	}

	ioc := newTestPair(t, "ETH-USDT")
	mustSubmit(t, ioc, mustLimitBuy(t, "ioc-bid-1", "alice", "ETH-USDT", "3000", "2", TIFIOC))
	if len(ioc.Snapshot(10).Bids) != 0 {
		t.Fatal("IOC remainder rested")
	}

	fok := newTestPair(t, "BTC-USDT")
	mustSubmit(t, fok, mustLimitSell(t, "ask-1", "alice", "BTC-USDT", "100", "1", TIFGTC))
	rejected := mustSubmit(t, fok, mustLimitBuy(t, "fok-bid-1", "bob", "BTC-USDT", "100", "2", TIFFOK))
	if rejected.Order.Status != StatusRejected || len(rejected.Trades) != 0 || !fok.Snapshot(10).Asks[0].Quantity.Equal(d("1")) {
		t.Fatal("FOK partially traded or removed the ask")
	}

	postOnly := newTestPair(t, "SOL-USDT")
	mustSubmit(t, postOnly, mustLimitSell(t, "ask-1", "alice", "SOL-USDT", "50", "1", TIFGTC))
	post := mustSubmit(t, postOnly, mustLimitBuy(t, "post-only-bid-1", "bob", "SOL-USDT", "50", "1", TIFPostOnly))
	if post.Order.Status != StatusRejected || len(postOnly.Snapshot(10).Bids) != 0 || len(postOnly.Snapshot(10).Asks) != 1 {
		t.Fatal("POST_ONLY took liquidity")
	}
}

// TestCancelRemovesMakerBeforeLaterTaker 确认撤掉的挂单不会再被后来的吃单成交。
func TestCancelRemovesMakerBeforeLaterTaker(t *testing.T) {
	pair := newTestPair(t, "BNB-USDT")
	ask := mustSubmit(t, pair, mustLimitSell(t, "ask-1", "alice", "BNB-USDT", "500", "3", TIFGTC))
	canceled, err := pair.Cancel(ask.Order.OrderID)
	if err != nil || canceled == nil {
		t.Fatal(err)
	}
	buy := mustSubmit(t, pair, mustLimitBuy(t, "bid-1", "bob", "BNB-USDT", "600", "3", TIFGTC))
	if len(buy.Trades) != 0 || buy.Order.Status != StatusNew || len(pair.Snapshot(10).Asks) != 0 {
		t.Fatal("canceled ask was still matchable")
	}
}

// TestSkipListAndTreeProduceSameBook 确认跳表和有序切片走出相同的盘口。
func TestSkipListAndTreeProduceSameBook(t *testing.T) {
	skip := newIndexedPair(t, "ETH-USDT", IndexSkipList)
	tree := newIndexedPair(t, "ETH-USDT", IndexTree)
	for _, pair := range []*Pair{skip, tree} {
		mustSubmit(t, pair, mustLimitSell(t, "ask-1", "alice", "ETH-USDT", "100", "1", TIFGTC))
		mustSubmit(t, pair, mustLimitSell(t, "ask-2", "bob", "ETH-USDT", "99", "1", TIFGTC))
		mustSubmit(t, pair, mustLimitSell(t, "ask-3", "carol", "ETH-USDT", "99", "1", TIFGTC))
		mustSubmit(t, pair, mustLimitBuy(t, "bid-1", "taker", "ETH-USDT", "101", "2.5", TIFGTC))
	}
	if skip.IndexType() != IndexSkipList || tree.IndexType() != IndexTree {
		t.Fatal("index type was not preserved")
	}
	left := skip.Snapshot(10).Asks
	right := tree.Snapshot(10).Asks
	if len(left) != len(right) || !left[0].Price.Equal(right[0].Price) || !left[0].Quantity.Equal(right[0].Quantity) {
		t.Fatalf("books diverged: %#v %#v", left, right)
	}
}

// TestSamePriceScaleSharesOneLevel 确认相同价格只占一档。
func TestSamePriceScaleSharesOneLevel(t *testing.T) {
	book := NewOrderBook("ETH-USDT", IndexSkipList)
	_, err := book.Submit(mustLimitSell(t, "ask-1", "alice", "ETH-USDT", "100.0", "1", TIFGTC))
	if err != nil {
		t.Fatal(err)
	}
	_, err = book.Submit(mustLimitSell(t, "ask-2", "bob", "ETH-USDT", "100.00", "2", TIFGTC))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := book.Snapshot(3)
	if len(snapshot.Asks) != 1 || !snapshot.Asks[0].Quantity.Equal(d("3")) {
		t.Fatalf("asks=%v", snapshot.Asks)
	}
}

// TestBidAndAskOrder 确认买盘从高到低、卖盘从低到高。
func TestBidAndAskOrder(t *testing.T) {
	bidsBook := NewOrderBook("ETH-USDT", IndexSkipList)
	asksBook := NewOrderBook("ETH-USDT", IndexSkipList)
	for _, price := range []string{"100", "101", "99"} {
		if _, err := bidsBook.Submit(mustLimitBuy(t, "bid-"+price, "alice", "ETH-USDT", price, "1", TIFGTC)); err != nil {
			t.Fatal(err)
		}
		if _, err := asksBook.Submit(mustLimitSell(t, "ask-"+price, "bob", "ETH-USDT", price, "1", TIFGTC)); err != nil {
			t.Fatal(err)
		}
	}
	bids := bidsBook.Snapshot(3).Bids
	asks := asksBook.Snapshot(3).Asks
	if !bids[0].Price.Equal(d("101")) || !bids[2].Price.Equal(d("99")) {
		t.Fatalf("bids=%v", bids)
	}
	if !asks[0].Price.Equal(d("99")) || !asks[2].Price.Equal(d("101")) {
		t.Fatalf("asks=%v", asks)
	}
}

// TestWriteAheadLogRestoresOpenCancelAndModify 确认重启后能从日志恢复挂单、撤单和改单。
func TestWriteAheadLogRestoresOpenCancelAndModify(t *testing.T) {
	dir := t.TempDir()
	openPath := filepath.Join(dir, "eth.wal")
	wal := mustWAL(t, openPath)
	pair := mustPairWithWAL(t, "ETH-USDT", IndexSkipList, wal)
	mustSubmit(t, pair, mustLimitBuy(t, "bid-1", "alice", "ETH-USDT", "3000", "2", TIFGTC))
	mustSubmit(t, pair, mustLimitSell(t, "ask-1", "bob", "ETH-USDT", "3100", "1.5", TIFGTC))
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	recovered := mustPairWithWAL(t, "ETH-USDT", IndexSkipList, mustWAL(t, openPath))
	snapshot := recovered.Snapshot(10)
	if !snapshot.Bids[0].Quantity.Equal(d("2")) || !snapshot.Bids[0].Price.Equal(d("3000")) {
		t.Fatalf("bids=%v", snapshot.Bids)
	}
	if !snapshot.Asks[0].Quantity.Equal(d("1.5")) || !snapshot.Asks[0].Price.Equal(d("3100")) {
		t.Fatalf("asks=%v", snapshot.Asks)
	}

	cancelPath := filepath.Join(dir, "btc.wal")
	cancelWAL := mustWAL(t, cancelPath)
	cancelPair := mustPairWithWAL(t, "BTC-USDT", IndexTree, cancelWAL)
	ask := mustSubmit(t, cancelPair, mustLimitSell(t, "ask-1", "alice", "BTC-USDT", "100", "1", TIFGTC))
	if _, err := cancelPair.Cancel(ask.Order.OrderID); err != nil {
		t.Fatal(err)
	}
	if err := cancelWAL.Close(); err != nil {
		t.Fatal(err)
	}
	restoredCancel := mustPairWithWAL(t, "BTC-USDT", IndexTree, mustWAL(t, cancelPath))
	if len(restoredCancel.Snapshot(10).Asks) != 0 {
		t.Fatal("canceled ask came back")
	}
	if _, ok := restoredCancel.FindOpen(1); ok {
		t.Fatal("canceled order is still open")
	}

	modifyPath := filepath.Join(dir, "modify.wal")
	modifyWAL := mustWAL(t, modifyPath)
	modifyPair := mustPairWithWAL(t, "BTC-USDT", IndexSkipList, modifyWAL)
	order := mustSubmit(t, modifyPair, mustLimitBuy(t, "bid-1", "alice", "BTC-USDT", "100", "1", TIFGTC))
	if _, ok, err := modifyPair.Modify(ModifyRequest{
		UserID: "alice", Symbol: "BTC-USDT", OrderID: order.Order.OrderID, NewPrice: d("101"), NewQuantity: d("2"),
	}); err != nil || !ok {
		t.Fatal(err)
	}
	if err := modifyWAL.Close(); err != nil {
		t.Fatal(err)
	}
	restoredModify := mustPairWithWAL(t, "BTC-USDT", IndexSkipList, mustWAL(t, modifyPath))
	modified := restoredModify.Snapshot(10).Bids
	if !modified[0].Price.Equal(d("101")) || !modified[0].Quantity.Equal(d("2")) {
		t.Fatalf("modified book=%v", modified)
	}
	if _, ok := restoredModify.FindOpen(1); ok {
		t.Fatal("old order was still open")
	}
	if _, ok := restoredModify.FindOpen(2); !ok {
		t.Fatal("replacement order was missing")
	}
}

// TestSymbolMismatch 确认订单交易对与订单簿不一致时会被拒绝。
func TestSymbolMismatch(t *testing.T) {
	pair := newTestPair(t, "BTC-USDT")
	_, err := pair.Submit(mustLimitBuy(t, "bid-1", "alice", "ETH-USDT", "3000", "1", TIFGTC))
	if !errors.Is(err, errSymbolBookMismatch) {
		t.Fatalf("err=%v", err)
	}
}

// TestEveLimitBuySettlement 确认限价买成交后，冻结被消耗，买卖双方余额正确。
func TestEveLimitBuySettlement(t *testing.T) {
	ex := mustExchange(t)
	defer ex.Close()
	mustDeposit(t, ex, "alice", "ETH", "1")
	mustDeposit(t, ex, "bob", "ETH", "1")
	mustDeposit(t, ex, "eve", "USDT", "402")
	mustExchangeSubmit(t, ex, mustLimitSell(t, "alice-ask", "alice", "ETH-USDT", "100", "1", TIFGTC))
	mustExchangeSubmit(t, ex, mustLimitSell(t, "bob-ask", "bob", "ETH-USDT", "100", "1", TIFGTC))
	result := mustExchangeSubmit(t, ex, mustLimitBuy(t, "eve-bid", "eve", "ETH-USDT", "100.5", "4", TIFGTC))

	if result.Order.Status != StatusPartiallyFilled || len(result.Trades) != 2 {
		t.Fatalf("status=%s trades=%d", result.Order.Status, len(result.Trades))
	}
	if !result.Trades[0].Price.Equal(d("100")) || !result.Trades[1].Price.Equal(d("100")) {
		t.Fatal("trade price was not the maker price")
	}
	bids := mustSnapshot(t, ex, "ETH-USDT").Bids
	if len(bids) != 1 || !bids[0].Price.Equal(d("100.5")) || !bids[0].Quantity.Equal(d("2")) {
		t.Fatalf("resting bid=%v", bids)
	}

	eveUSDT := ex.Ledger.Balance("eve", "USDT")
	eveETH := ex.Ledger.Balance("eve", "ETH")
	if !eveUSDT.Frozen.Equal(d("201")) || !eveUSDT.Available.Equal(d("1")) || !eveETH.Available.Equal(d("2")) {
		t.Fatalf("eve USDT=%s/%s ETH=%s", eveUSDT.Available, eveUSDT.Frozen, eveETH.Available)
	}
	aliceETH := ex.Ledger.Balance("alice", "ETH")
	aliceUSDT := ex.Ledger.Balance("alice", "USDT")
	if !aliceETH.Frozen.IsZero() || !aliceETH.Available.IsZero() || !aliceUSDT.Available.Equal(d("100")) {
		t.Fatalf("alice ETH=%s/%s USDT=%s", aliceETH.Available, aliceETH.Frozen, aliceUSDT.Available)
	}

	if _, err := ex.Cancel("ETH-USDT", result.Order.OrderID); err != nil {
		t.Fatal(err)
	}
	released := ex.Ledger.Balance("eve", "USDT")
	if !released.Frozen.IsZero() || !released.Available.Equal(d("202")) {
		t.Fatalf("after cancel available=%s frozen=%s", released.Available, released.Frozen)
	}
}

// TestSettlementIsIdempotent 确认同一笔成交结算两次不会重复改余额。
func TestSettlementIsIdempotent(t *testing.T) {
	ex := mustExchange(t)
	defer ex.Close()
	mustDeposit(t, ex, "alice", "ETH", "1")
	mustDeposit(t, ex, "bob", "USDT", "100")
	first := mustExchangeSubmit(t, ex, mustLimitSell(t, "ask", "alice", "ETH-USDT", "100", "1", TIFGTC))
	second := mustExchangeSubmit(t, ex, mustLimitBuy(t, "bid", "bob", "ETH-USDT", "100", "1", TIFGTC))
	if err := ex.Ledger.Settle(second, func(orderID int64) (*Order, bool) {
		if orderID == first.Order.OrderID {
			return first.Order, true
		}
		if orderID == second.Order.OrderID {
			return second.Order, true
		}
		return nil, false
	}); err != nil {
		t.Fatal(err)
	}
	if !ex.Ledger.Balance("bob", "ETH").Available.Equal(d("1")) || !ex.Ledger.Balance("alice", "USDT").Available.Equal(d("100")) {
		t.Fatal("duplicate settlement changed balances")
	}
}

// TestConcurrentBidsShareOnePriceLevel 确认并发买到同一价格时仍然合成一档。
func TestConcurrentBidsShareOnePriceLevel(t *testing.T) {
	service, err := NewService(1024, 2*timeSecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	const orders = 200
	errCh := make(chan error, orders)
	for i := 0; i < orders; i++ {
		i := i
		go func() {
			_, err := service.Submit(mustLimitBuy(t, "bid-"+itoa(i), "user-"+itoa(i), "ETH-USDT", "3000", "1", TIFGTC))
			errCh <- err
		}()
	}
	for i := 0; i < orders; i++ {
		if err := <-errCh; err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := service.Snapshot("ETH-USDT", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Bids) != 1 || !snapshot.Bids[0].Quantity.Equal(d("200")) {
		t.Fatalf("bids=%v", snapshot.Bids)
	}
	stats, ok := service.EngineStats("ETH-USDT")
	if !ok || stats.HealthStatus != "OK" || stats.QueueSize != 0 || stats.RejectedTasks != 0 || stats.ProcessedTasks < orders {
		t.Fatalf("stats=%+v ok=%v", stats, ok)
	}
}

// newTestPair 创建一个不写盘的测试交易对。
func newTestPair(t *testing.T, symbol string) *Pair {
	t.Helper()
	pair, err := NewPair(symbol, PairConfig{})
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

// newIndexedPair 按指定索引类型创建测试交易对。
func newIndexedPair(t *testing.T, symbol string, index IndexType) *Pair {
	t.Helper()
	pair, err := NewPair(symbol, PairConfig{Index: index})
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

// mustPairWithWAL 创建使用指定日志的交易对，失败则终止测试。
func mustPairWithWAL(t *testing.T, symbol string, index IndexType, wal *FileWAL) *Pair {
	t.Helper()
	pair, err := NewPair(symbol, PairConfig{Index: index, WAL: wal})
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

// mustWAL 打开测试用的文件日志。
func mustWAL(t *testing.T, path string) *FileWAL {
	t.Helper()
	wal, err := OpenFileWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	return wal
}

// mustExchange 创建带账本的测试交易所。
func mustExchange(t *testing.T) *Exchange {
	t.Helper()
	ex, err := NewExchange(128, 2*timeSecond)
	if err != nil {
		t.Fatal(err)
	}
	return ex
}

// mustDeposit 给测试用户充入指定资产。
func mustDeposit(t *testing.T, ex *Exchange, user, asset, amount string) {
	t.Helper()
	if err := ex.Ledger.Deposit(user, asset, d(amount)); err != nil {
		t.Fatal(err)
	}
}

// mustSubmit 向交易对提交订单，失败则终止测试。
func mustSubmit(t *testing.T, pair *Pair, request OrderRequest) MatchResult {
	t.Helper()
	result, err := pair.Submit(request)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// mustExchangeSubmit 经交易所提交订单，包含冻结和结算。
func mustExchangeSubmit(t *testing.T, ex *Exchange, request OrderRequest) MatchResult {
	t.Helper()
	result, err := ex.Submit(request)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// mustSnapshot 读取盘口，失败则终止测试。
func mustSnapshot(t *testing.T, ex *Exchange, symbol string) BookSnapshot {
	t.Helper()
	snapshot, err := ex.Service.Snapshot(symbol, 10)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// mustLimitBuy 构造限价买单。
func mustLimitBuy(t *testing.T, client, user, symbol, price, quantity string, tif TimeInForce) OrderRequest {
	t.Helper()
	request, err := LimitBuy(client, user, symbol, d(price), d(quantity), tif)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

// mustLimitSell 构造限价卖单。
func mustLimitSell(t *testing.T, client, user, symbol, price, quantity string, tif TimeInForce) OrderRequest {
	t.Helper()
	request, err := LimitSell(client, user, symbol, d(price), d(quantity), tif)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

// mustMarketBuy 构造市价买单。
func mustMarketBuy(t *testing.T, client, user, symbol, quantity string) OrderRequest {
	t.Helper()
	request, err := MarketBuy(client, user, symbol, d(quantity))
	if err != nil {
		t.Fatal(err)
	}
	return request
}

// d 把测试里的十进制字符串转成定点数。
func d(value string) decimal.Decimal {
	return decimal.RequireFromString(value)
}

const timeSecond = 1_000_000_000

// itoa 把测试序号转成字符串，用来生成不重复的客户端订单号。
func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := make([]byte, 0, 4)
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
