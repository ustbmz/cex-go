package matching

import (
	"fmt"
	"sync"

	"github.com/shopspring/decimal"
)

type Balance struct {
	Available decimal.Decimal
	Frozen    decimal.Decimal
}

type Ledger struct {
	mu           sync.Mutex
	accounts     map[string]*Balance
	reservations map[string]*reservation
	settled      map[string]struct{}
}

type reservation struct {
	userID    string
	clientID  string
	asset     string
	remaining decimal.Decimal
	status    string
}

func NewLedger() *Ledger {
	return &Ledger{
		accounts:     map[string]*Balance{},
		reservations: map[string]*reservation{},
		settled:      map[string]struct{}{},
	}
}

func (l *Ledger) Deposit(userID, asset string, amount decimal.Decimal) error {
	if !amount.IsPositive() {
		return fmt.Errorf("deposit amount must be positive")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	account := l.account(userID, asset)
	account.Available = account.Available.Add(amount)
	return nil
}

func (l *Ledger) Balance(userID, asset string) Balance {
	l.mu.Lock()
	defer l.mu.Unlock()
	account := l.accounts[accountKey(userID, asset)]
	if account == nil {
		return Balance{}
	}
	return *account
}

func (l *Ledger) Reserve(request OrderRequest, marketBuyQuote *decimal.Decimal) error {
	amount, asset, err := reservationAmount(request, marketBuyQuote)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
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
	l.reservations[key] = &reservation{
		userID:    request.UserID,
		clientID:  request.ClientOrderID,
		asset:     asset,
		remaining: amount,
		status:    "OPEN",
	}
	return nil
}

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

func (l *Ledger) Release(order *Order) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.release(order.UserID, order.ClientOrderID)
	return nil
}

func (l *Ledger) ReleaseClient(userID, clientOrderID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.release(userID, clientOrderID)
	return nil
}

func (l *Ledger) settleOrder(trade Trade, taker, maker, userOrder *Order, role string) error {
	reservation := l.reservations[reservationKey(userOrder.UserID, userOrder.ClientOrderID)]
	if reservation == nil {
		return nil
	}
	key := trade.Symbol + ":" + taker.ClientOrderID + ":" + maker.ClientOrderID + ":" + userOrder.ClientOrderID + ":" + role
	if _, done := l.settled[key]; done {
		return nil
	}
	quoteQuantity := trade.Price.Mul(trade.Quantity)
	if userOrder.Side == SideSell {
		if err := l.consume(reservation, trade.Quantity); err != nil {
			return err
		}
		l.credit(reservation.userID, quoteAsset(trade.Symbol), quoteQuantity)
	} else {
		frozenReduction := quoteQuantity
		if userOrder.Type == TypeLimit {
			frozenReduction = userOrder.price().Mul(trade.Quantity)
		}
		if err := l.consume(reservation, frozenReduction); err != nil {
			return err
		}
		improvement := frozenReduction.Sub(quoteQuantity)
		if improvement.IsNegative() {
			return fmt.Errorf("trade cost exceeds reserved quote balance")
		}
		quote := quoteAsset(trade.Symbol)
		if improvement.IsPositive() {
			l.credit(reservation.userID, quote, improvement)
		}
		l.credit(reservation.userID, baseAsset(trade.Symbol), trade.Quantity)
	}
	l.settled[key] = struct{}{}
	return nil
}

func (l *Ledger) consume(reservation *reservation, amount decimal.Decimal) error {
	if !amount.IsPositive() || reservation.remaining.Cmp(amount) < 0 {
		return fmt.Errorf("settlement exceeds reserved balance")
	}
	account := l.account(reservation.userID, reservation.asset)
	if account.Frozen.Cmp(amount) < 0 {
		return fmt.Errorf("frozen balance is inconsistent with reservation")
	}
	account.Frozen = account.Frozen.Sub(amount)
	reservation.remaining = reservation.remaining.Sub(amount)
	return nil
}

func (l *Ledger) credit(userID, asset string, amount decimal.Decimal) {
	account := l.account(userID, asset)
	account.Available = account.Available.Add(amount)
}

func (l *Ledger) release(userID, clientOrderID string) {
	reservation := l.reservations[reservationKey(userID, clientOrderID)]
	if reservation == nil {
		return
	}
	if reservation.remaining.IsZero() {
		reservation.status = "RELEASED"
		return
	}
	account := l.account(reservation.userID, reservation.asset)
	account.Frozen = account.Frozen.Sub(reservation.remaining)
	account.Available = account.Available.Add(reservation.remaining)
	reservation.remaining = decimal.Zero
	reservation.status = "RELEASED"
}

func (l *Ledger) account(userID, asset string) *Balance {
	key := accountKey(userID, asset)
	account := l.accounts[key]
	if account == nil {
		account = &Balance{}
		l.accounts[key] = account
	}
	return account
}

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

func baseAsset(symbol string) string {
	base, _, _ := splitSymbol(symbol)
	return base
}

func quoteAsset(symbol string) string {
	_, quote, _ := splitSymbol(symbol)
	return quote
}

func accountKey(userID, asset string) string {
	return userID + ":" + asset
}

func reservationKey(userID, clientOrderID string) string {
	return userID + ":" + clientOrderID
}
