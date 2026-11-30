package matching

import (
	"errors"
	"strings"
)

var errSymbolBookMismatch = errors.New("request symbol does not match this order book")

func normalizeSymbol(symbol string) string {
	return strings.ToUpper(strings.TrimSpace(symbol))
}
