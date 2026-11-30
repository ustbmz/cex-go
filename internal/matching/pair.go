package matching

type Pair struct {
	book      *OrderBook
	wal       WAL
	onEvent   func(Event)
	recent    []Trade
	maxRecent int
}

type PairConfig struct {
	Index   IndexType
	WAL     WAL
	OnEvent func(Event)
}

func NewPair(symbol string, cfg PairConfig) (*Pair, error) {
	if cfg.WAL == nil {
		cfg.WAL = NopWAL{}
	}
	book := NewOrderBook(symbol, cfg.Index)
	records, err := cfg.WAL.ReadAll()
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if err := replay(book, record); err != nil {
			return nil, err
		}
	}
	return &Pair{book: book, wal: cfg.WAL, onEvent: cfg.OnEvent, maxRecent: 50}, nil
}

func (p *Pair) Symbol() string { return p.book.Symbol() }

func (p *Pair) IndexType() IndexType { return p.book.IndexType() }

func (p *Pair) Submit(request OrderRequest) (MatchResult, error) {
	// This port has no external market maker. Strip the flag before the log,
	// so a restarted book does not treat a market remainder as an external route.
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

func (p *Pair) Cancel(orderID int64) (*Order, error) {
	if err := p.wal.AppendCancel(orderID); err != nil {
		return nil, err
	}
	order, ok := p.book.Cancel(orderID)
	if ok {
		p.emit(Event{Type: EventCanceled, Order: order})
	}
	if !ok {
		return nil, nil
	}
	return order, nil
}

func (p *Pair) Modify(request ModifyRequest) (MatchResult, bool, error) {
	if err := p.wal.AppendModify(request); err != nil {
		return MatchResult{}, false, err
	}
	result, ok, err := p.book.Modify(request)
	if err != nil || !ok {
		return result, ok, err
	}
	p.emit(Event{Type: EventAccepted, Order: result.Order})
	for i := range result.Trades {
		trade := result.Trades[i]
		p.remember(trade)
		p.emit(Event{Type: EventTrade, Trade: &trade})
	}
	return result, true, nil
}

func (p *Pair) Snapshot(depth int) BookSnapshot {
	return p.book.Snapshot(depth)
}

func (p *Pair) FindOpen(orderID int64) (*Order, bool) {
	return p.book.FindOpen(orderID)
}

func (p *Pair) Find(orderID int64) (*Order, bool) {
	return p.book.Find(orderID)
}

func (p *Pair) OrdersForUser(userID string) []*Order {
	return p.book.OrdersForUser(userID)
}

func (p *Pair) RecentTrades(limit int) []Trade {
	if limit <= 0 || len(p.recent) == 0 {
		return nil
	}
	if limit > len(p.recent) {
		limit = len(p.recent)
	}
	out := make([]Trade, limit)
	copy(out, p.recent[:limit])
	return out
}

func (p *Pair) remember(trade Trade) {
	p.recent = append([]Trade{trade}, p.recent...)
	if len(p.recent) > p.maxRecent {
		p.recent = p.recent[:p.maxRecent]
	}
}

func (p *Pair) emit(event Event) {
	if p.onEvent != nil {
		p.onEvent(event)
	}
}

func replay(book *OrderBook, record walRecord) error {
	switch record.Op {
	case "SUBMIT":
		_, err := book.submit(record.Request, false)
		return err
	case "CANCEL":
		book.Cancel(record.OrderID)
		return nil
	case "MODIFY":
		_, _, err := book.Modify(record.Modify)
		return err
	default:
		return nil
	}
}
