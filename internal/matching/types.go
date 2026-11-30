// Package spotmatch is a Go port of the teaching spot matcher.
// It keeps the same matching rules: price-time priority, maker price,
// GTC/IOC/FOK/POST_ONLY, one queue per symbol, then freeze and settle.
package matching

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

type Side string

const (
	SideBuy  Side = "BUY"
	SideSell Side = "SELL"
)

type OrderType string

const (
	TypeLimit  OrderType = "LIMIT"
	TypeMarket OrderType = "MARKET"
)

type TimeInForce string

const (
	TIFGTC      TimeInForce = "GTC"
	TIFIOC      TimeInForce = "IOC"
	TIFFOK      TimeInForce = "FOK"
	TIFPostOnly TimeInForce = "POST_ONLY"
)

type OrderStatus string

const (
	StatusNew                     OrderStatus = "NEW"
	StatusPartiallyFilledInternal OrderStatus = "PARTIALLY_FILLED_INTERNAL"
	StatusRoutingExternal         OrderStatus = "ROUTING_EXTERNAL"
	StatusPartiallyFilledExternal OrderStatus = "PARTIALLY_FILLED_EXTERNAL"
	StatusExternalRejected        OrderStatus = "EXTERNAL_REJECTED"
	StatusExternalTimeout         OrderStatus = "EXTERNAL_TIMEOUT"
	StatusPartiallyFilled         OrderStatus = "PARTIALLY_FILLED"
	StatusFilled                  OrderStatus = "FILLED"
	StatusCanceled                OrderStatus = "CANCELED"
	StatusRejected                OrderStatus = "REJECTED"
	StatusFailed                  OrderStatus = "FAILED"
)

type IndexType string

const (
	IndexSkipList IndexType = "SKIP_LIST"
	IndexTree     IndexType = "RED_BLACK_TREE"
)

type OrderRequest struct {
	ClientOrderID string
	UserID        string
	Symbol        string
	Side          Side
	Type          OrderType
	TimeInForce   TimeInForce
	Price         *decimal.Decimal
	Quantity      decimal.Decimal
	AllowExternal bool
}

type ModifyRequest struct {
	UserID      string
	Symbol      string
	OrderID     int64
	NewPrice    decimal.Decimal
	NewQuantity decimal.Decimal
}

type Order struct {
	OrderID       int64
	Sequence      int64
	ClientOrderID string
	UserID        string
	Symbol        string
	Side          Side
	Type          OrderType
	TimeInForce   TimeInForce
	AllowExternal bool
	Price         *decimal.Decimal
	Quantity      decimal.Decimal
	Remaining     decimal.Decimal
	Status        OrderStatus
	CreatedAt     time.Time
}

type Trade struct {
	TradeID      int64
	Symbol       string
	TakerOrderID int64
	MakerOrderID int64
	TakerSide    Side
	Price        decimal.Decimal
	Quantity     decimal.Decimal
	TradedAt     time.Time
}

type MatchResult struct {
	Order  *Order
	Trades []Trade
}

type BookLevel struct {
	Price    decimal.Decimal
	Quantity decimal.Decimal
}

type BookSnapshot struct {
	Symbol string
	Bids   []BookLevel
	Asks   []BookLevel
}

func LimitBuy(clientOrderID, userID, symbol string, price, quantity decimal.Decimal, tif TimeInForce) (OrderRequest, error) {
	if tif == "" {
		tif = TIFGTC
	}
	return NewOrderRequest(clientOrderID, userID, symbol, SideBuy, TypeLimit, tif, &price, quantity, false)
}

func LimitSell(clientOrderID, userID, symbol string, price, quantity decimal.Decimal, tif TimeInForce) (OrderRequest, error) {
	if tif == "" {
		tif = TIFGTC
	}
	return NewOrderRequest(clientOrderID, userID, symbol, SideSell, TypeLimit, tif, &price, quantity, false)
}

func MarketBuy(clientOrderID, userID, symbol string, quantity decimal.Decimal) (OrderRequest, error) {
	return NewOrderRequest(clientOrderID, userID, symbol, SideBuy, TypeMarket, TIFIOC, nil, quantity, true)
}

func MarketSell(clientOrderID, userID, symbol string, quantity decimal.Decimal) (OrderRequest, error) {
	return NewOrderRequest(clientOrderID, userID, symbol, SideSell, TypeMarket, TIFIOC, nil, quantity, true)
}

func NewOrderRequest(
	clientOrderID, userID, symbol string,
	side Side,
	orderType OrderType,
	tif TimeInForce,
	price *decimal.Decimal,
	quantity decimal.Decimal,
	allowExternal bool,
) (OrderRequest, error) {
	if err := requireText(clientOrderID, "clientOrderId"); err != nil {
		return OrderRequest{}, err
	}
	if err := requireText(userID, "userId"); err != nil {
		return OrderRequest{}, err
	}
	if err := requireText(symbol, "symbol"); err != nil {
		return OrderRequest{}, err
	}
	if side != SideBuy && side != SideSell {
		return OrderRequest{}, fmt.Errorf("side is required")
	}
	if orderType != TypeLimit && orderType != TypeMarket {
		return OrderRequest{}, fmt.Errorf("order type is required")
	}
	if tif == "" {
		if orderType == TypeLimit {
			tif = TIFGTC
		} else {
			tif = TIFIOC
		}
	}
	if !quantity.IsPositive() {
		return OrderRequest{}, fmt.Errorf("quantity must be positive")
	}
	if orderType == TypeLimit {
		if price == nil || !price.IsPositive() {
			return OrderRequest{}, fmt.Errorf("limit price must be positive")
		}
	}
	if orderType == TypeMarket && price != nil {
		return OrderRequest{}, fmt.Errorf("market order price must be null")
	}
	if orderType == TypeMarket && tif == TIFPostOnly {
		return OrderRequest{}, fmt.Errorf("market order cannot be post-only")
	}
	return OrderRequest{
		ClientOrderID: strings.TrimSpace(clientOrderID),
		UserID:        strings.TrimSpace(userID),
		Symbol:        strings.ToUpper(strings.TrimSpace(symbol)),
		Side:          side,
		Type:          orderType,
		TimeInForce:   tif,
		Price:         price,
		Quantity:      quantity,
		AllowExternal: allowExternal,
	}, nil
}

func (o *Order) FilledQuantity() decimal.Decimal {
	return o.Quantity.Sub(o.Remaining)
}

func (o *Order) fill(quantity decimal.Decimal) {
	o.Remaining = o.Remaining.Sub(quantity)
	if o.Remaining.IsZero() {
		o.Status = StatusFilled
	} else {
		o.Status = StatusPartiallyFilled
	}
}

func (o *Order) restOnBook() {
	if o.Remaining.Equal(o.Quantity) {
		o.Status = StatusNew
	} else {
		o.Status = StatusPartiallyFilled
	}
}

func (o *Order) routeExternal() {
	if o.Remaining.Equal(o.Quantity) {
		o.Status = StatusRoutingExternal
	} else {
		o.Status = StatusPartiallyFilledInternal
	}
}

func (o *Order) cancel() {
	o.Status = StatusCanceled
}

func (o *Order) reject() {
	o.Status = StatusRejected
}

func (o *Order) price() decimal.Decimal {
	if o.Price == nil {
		return decimal.Zero
	}
	return *o.Price
}

func isTerminal(status OrderStatus) bool {
	switch status {
	case StatusNew, StatusPartiallyFilled, StatusPartiallyFilledInternal, StatusPartiallyFilledExternal, StatusRoutingExternal:
		return false
	default:
		return true
	}
}

func requireText(value, name string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s must not be blank", name)
	}
	return nil
}

func clientOrderKey(symbol, userID, clientOrderID string) string {
	return symbol + ":" + userID + ":" + clientOrderID
}

func splitSymbol(symbol string) (base, quote string, err error) {
	base, quote, ok := strings.Cut(symbol, "-")
	if !ok || base == "" || quote == "" || strings.Contains(quote, "-") {
		return "", "", fmt.Errorf("symbol must look like ETH-USDT")
	}
	return base, quote, nil
}
