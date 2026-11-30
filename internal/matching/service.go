package matching

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

type Service struct {
	queueSize int
	timeout   time.Duration
	ledger    *Ledger
	mu        sync.Mutex
	runtimes  map[string]*runtime
}

type runtime struct {
	pair   *Pair
	engine *Engine
}

func NewService(queueSize int, timeout time.Duration, ledger *Ledger) (*Service, error) {
	if queueSize <= 0 {
		return nil, fmt.Errorf("commandQueueSize must be positive")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("commandTimeout must be positive")
	}
	return &Service{
		queueSize: queueSize,
		timeout:   timeout,
		ledger:    ledger,
		runtimes:  map[string]*runtime{},
	}, nil
}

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

func (s *Service) Cancel(symbol string, orderID int64) (*Order, error) {
	symbol = normalizeSymbol(symbol)
	s.mu.Lock()
	rt := s.runtimes[symbol]
	s.mu.Unlock()
	if rt == nil {
		return nil, nil
	}
	value, err := rt.engine.Call(symbol, s.timeout, func() (any, error) {
		order, err := rt.pair.Cancel(orderID)
		if err != nil || order == nil {
			return order, err
		}
		if s.ledger != nil {
			if releaseErr := s.ledger.Release(order); releaseErr != nil {
				return order, releaseErr
			}
		}
		return order, nil
	})
	if err != nil {
		if order, ok := value.(*Order); ok {
			return order, err
		}
		return nil, err
	}
	order, _ := value.(*Order)
	return order, nil
}

func (s *Service) Snapshot(symbol string, depth int) (BookSnapshot, error) {
	rt, err := s.runtime(symbol)
	if err != nil {
		return BookSnapshot{}, err
	}
	value, err := rt.engine.Call(rt.pair.Symbol(), s.timeout, func() (any, error) {
		return rt.pair.Snapshot(depth), nil
	})
	if err != nil {
		return BookSnapshot{}, err
	}
	return value.(BookSnapshot), nil
}

func (s *Service) FindOrder(symbol string, orderID int64) (*Order, bool, error) {
	symbol = normalizeSymbol(symbol)
	s.mu.Lock()
	rt := s.runtimes[symbol]
	s.mu.Unlock()
	if rt == nil {
		return nil, false, nil
	}
	value, err := rt.engine.Call(symbol, s.timeout, func() (any, error) {
		order, ok := rt.pair.Find(orderID)
		return foundOrder{order: order, ok: ok}, nil
	})
	if err != nil {
		return nil, false, err
	}
	found := value.(foundOrder)
	return found.order, found.ok, nil
}

func (s *Service) OrdersForUser(userID string) ([]*Order, error) {
	s.mu.Lock()
	runtimes := make([]*runtime, 0, len(s.runtimes))
	for _, rt := range s.runtimes {
		runtimes = append(runtimes, rt)
	}
	s.mu.Unlock()

	orders := make([]*Order, 0)
	for _, rt := range runtimes {
		value, err := rt.engine.Call(rt.pair.Symbol(), s.timeout, func() (any, error) {
			return rt.pair.OrdersForUser(userID), nil
		})
		if err != nil {
			return nil, err
		}
		orders = append(orders, value.([]*Order)...)
	}
	sortOrders(orders)
	return orders, nil
}

func (s *Service) EngineStats(symbol string) (EngineStats, bool) {
	symbol = normalizeSymbol(symbol)
	s.mu.Lock()
	rt := s.runtimes[symbol]
	s.mu.Unlock()
	if rt == nil {
		return EngineStats{}, false
	}
	return rt.engine.Stats(), true
}

func (s *Service) StartSymbols(symbols []string) error {
	for _, symbol := range symbols {
		if _, err := s.runtime(symbol); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Close() {
	s.mu.Lock()
	runtimes := s.runtimes
	s.runtimes = map[string]*runtime{}
	s.mu.Unlock()
	for _, rt := range runtimes {
		rt.engine.Close()
		_ = rt.pair.wal.Close()
	}
}

func (s *Service) runtime(symbol string) (*runtime, error) {
	symbol = normalizeSymbol(symbol)
	if symbol == "" {
		return nil, fmt.Errorf("symbol must not be blank")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rt := s.runtimes[symbol]; rt != nil {
		return rt, nil
	}
	pair, err := NewPair(symbol, PairConfig{})
	if err != nil {
		return nil, err
	}
	rt := &runtime{pair: pair, engine: NewEngine(symbol, s.queueSize)}
	s.runtimes[symbol] = rt
	return rt, nil
}

type foundOrder struct {
	order *Order
	ok    bool
}

type Exchange struct {
	Service *Service
	Ledger  *Ledger
}

func NewExchange(queueSize int, timeout time.Duration) (*Exchange, error) {
	ledger := NewLedger()
	service, err := NewService(queueSize, timeout, ledger)
	if err != nil {
		return nil, err
	}
	return &Exchange{Service: service, Ledger: ledger}, nil
}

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

func (ex *Exchange) Cancel(symbol string, orderID int64) (*Order, error) {
	return ex.Service.Cancel(symbol, orderID)
}

func (ex *Exchange) Close() {
	ex.Service.Close()
}

func QuoteForMarketBuy(snapshot BookSnapshot, quantity decimal.Decimal) (decimal.Decimal, error) {
	remaining := quantity
	quote := decimal.Zero
	for _, ask := range snapshot.Asks {
		if remaining.IsZero() {
			break
		}
		filled := decimal.Min(ask.Quantity, remaining)
		quote = quote.Add(ask.Price.Mul(filled))
		remaining = remaining.Sub(filled)
	}
	if remaining.IsPositive() {
		return decimal.Decimal{}, fmt.Errorf("market buy has insufficient sell-side liquidity")
	}
	return quote, nil
}
