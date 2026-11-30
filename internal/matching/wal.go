// 交易对预写日志。每条命令先追加并刷盘，进程重启后按顺序重放。

package matching

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/shopspring/decimal"
)

// EventType 区分订单接受、成交和撤销三类通知。
type EventType string

const (
	EventAccepted EventType = "ORDER_ACCEPTED"
	EventTrade    EventType = "TRADE_EXECUTED"
	EventCanceled EventType = "ORDER_CANCELED"
)

// Event 是订单被接受、产生成交或订单被撤销时交给监听方的通知。
type Event struct {
	// 通知类型：订单接受、成交或撤销。
	Type  EventType
	// 这条通知涉及的订单。成交通知里是吃单或挂单之一，由发送方决定。
	Order *Order
	// 成交通知里的成交；不是成交时为空。
	Trade *Trade
}

type WAL interface {
	// AppendSubmit 在撮合前记录提交请求。
	AppendSubmit(OrderRequest) error
	// AppendCancel 在撤单前记录订单号。
	AppendCancel(int64) error
	// AppendModify 在改单前记录新的价格和数量。
	AppendModify(ModifyRequest) error
	// ReadAll 按写入顺序读出全部命令，供启动时重放。
	ReadAll() ([]walRecord, error)
	// Close 关闭日志文件。
	Close() error
}

// walRecord 是从日志解出来的一条命令，供重放使用。
type walRecord struct {
	// 日志序号，同一文件内递增。
	Seq     uint64
	// 命令种类：SUBMIT、CANCEL 或 MODIFY。
	Op      string
	// 提交命令里的原始订单请求。
	Request OrderRequest
	// 撤销命令要取消的订单号。
	OrderID int64
	// 改单命令的新价格和数量。
	Modify  ModifyRequest
}

// NopWAL 不写任何日志，适合纯内存测试。它没有需要保存的字段。
type NopWAL struct{}

// AppendSubmit 空实现，直接返回成功。
func (NopWAL) AppendSubmit(OrderRequest) error  { return nil }
// AppendCancel 空实现，直接返回成功。
func (NopWAL) AppendCancel(int64) error         { return nil }
// AppendModify 空实现，直接返回成功。
func (NopWAL) AppendModify(ModifyRequest) error { return nil }
// ReadAll 空实现，表示没有历史命令。
func (NopWAL) ReadAll() ([]walRecord, error)    { return nil, nil }
// Close 空实现，没有文件需要关闭。
func (NopWAL) Close() error                     { return nil }

// FileWAL 把命令追加成 JSON 行，并在每次写入后 Sync。
type FileWAL struct {
	// 日志文件路径。
	path string
	// 以读写方式打开的日志文件。
	file *os.File
	// 已经写过的最大序号。
	seq  uint64
}

// OpenFileWAL 打开或创建日志文件，并记住已有记录的最大序号。
func OpenFileWAL(path string) (*FileWAL, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		if filepath.Dir(path) != "." {
			return nil, err
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	wal := &FileWAL{path: path, file: file}
	records, err := wal.read()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if len(records) > 0 {
		wal.seq = records[len(records)-1].Seq
	}
	if _, err := file.Seek(0, os.SEEK_END); err != nil {
		_ = file.Close()
		return nil, err
	}
	return wal, nil
}

// AppendSubmit 把下单请求追加成一行并刷盘。
func (w *FileWAL) AppendSubmit(request OrderRequest) error {
	return w.append(walLine{Op: "SUBMIT", Request: encodeRequest(request)})
}

// AppendCancel 把撤单订单号追加成一行并刷盘。
func (w *FileWAL) AppendCancel(orderID int64) error {
	if orderID <= 0 {
		return fmt.Errorf("orderId must be positive")
	}
	return w.append(walLine{Op: "CANCEL", OrderID: orderID})
}

// AppendModify 把改单内容追加成一行并刷盘。
func (w *FileWAL) AppendModify(request ModifyRequest) error {
	return w.append(walLine{Op: "MODIFY", Modify: encodeModify(request)})
}

// ReadAll 重新读出文件中的全部命令。
func (w *FileWAL) ReadAll() ([]walRecord, error) {
	return w.read()
}

// Close 关闭日志文件。
func (w *FileWAL) Close() error {
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// append 分配下一个序号，把一行 JSON 写到文件末尾并 Sync。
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

// read 逐行解析日志。空行跳过，损坏的 JSON 会返回错误。
func (w *FileWAL) read() ([]walRecord, error) {
	stat, err := os.Stat(w.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if stat.Size() == 0 {
		return nil, nil
	}
	file, err := os.Open(w.path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	records := make([]walRecord, 0)
	scanner := bufio.NewScanner(file)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		text := scanner.Text()
		if text == "" {
			continue
		}
		var line walLine
		if err := json.Unmarshal([]byte(text), &line); err != nil {
			return nil, fmt.Errorf("malformed matching wal at line %d: %w", lineNo, err)
		}
		record, err := line.decode()
		if err != nil {
			return nil, fmt.Errorf("malformed matching wal at line %d: %w", lineNo, err)
		}
		records = append(records, record)
	}
	return records, scanner.Err()
}

// walLine 是日志文件里的一行 JSON。
type walLine struct {
	// 这一行的序号。
	Seq     uint64         `json:"seq"`
	// 这一行的命令种类。
	Op      string         `json:"op"`
	// 提交命令的请求体，其他命令为空。
	Request *storedRequest `json:"request,omitempty"`
	// 撤销命令的订单号。
	OrderID int64          `json:"orderId,omitempty"`
	// 改单命令的内容。
	Modify  *storedModify  `json:"modify,omitempty"`
}

// storedRequest 是写入日志的下单请求，价格和数量用字符串保存精度。
type storedRequest struct {
	// 调用方提供的幂等订单号。
	ClientOrderID string `json:"clientOrderId"`
	// 下单用户。
	UserID        string `json:"userId"`
	// 交易对。
	Symbol        string `json:"symbol"`
	// 买或卖。
	Side          Side   `json:"side"`
	// 限价或市价。
	Type          string `json:"type"`
	// 订单有效方式，例如 GTC、IOC、FOK、POST_ONLY。
	TimeInForce   string `json:"timeInForce"`
	// 限价价格的十进制字符串。市价单可以为空。
	Price         string `json:"price,omitempty"`
	// 委托数量的十进制字符串。
	Quantity      string `json:"quantity"`
	// 是否允许把剩余量交给外部做市。当前提交路径会在写日志前关掉它。
	AllowExternal bool   `json:"allowExternal"`
}

// storedModify 是写入日志的改单请求。
type storedModify struct {
	// 发起改单的用户，必须与原订单一致。
	UserID      string `json:"userId"`
	// 原订单的交易对。
	Symbol      string `json:"symbol"`
	// 要替换的未完成订单号。
	OrderID     int64  `json:"orderId"`
	// 改单后的价格。
	NewPrice    string `json:"newPrice"`
	// 改单后的数量。
	NewQuantity string `json:"newQuantity"`
}

// encodeRequest 把订单请求转成可写入 JSON 的字符串形式。
func encodeRequest(request OrderRequest) *storedRequest {
	stored := &storedRequest{
		ClientOrderID: request.ClientOrderID,
		UserID:        request.UserID,
		Symbol:        request.Symbol,
		Side:          request.Side,
		Type:          string(request.Type),
		TimeInForce:   string(request.TimeInForce),
		Quantity:      request.Quantity.String(),
		AllowExternal: request.AllowExternal,
	}
	if request.Price != nil {
		stored.Price = request.Price.String()
	}
	return stored
}

// encodeModify 把改单请求转成可写入 JSON 的字符串形式。
func encodeModify(request ModifyRequest) *storedModify {
	return &storedModify{
		UserID:      request.UserID,
		Symbol:      request.Symbol,
		OrderID:     request.OrderID,
		NewPrice:    request.NewPrice.String(),
		NewQuantity: request.NewQuantity.String(),
	}
}

// decode 把一行日志还原成重放用的命令。
func (line walLine) decode() (walRecord, error) {
	record := walRecord{Seq: line.Seq, Op: line.Op, OrderID: line.OrderID}
	switch line.Op {
	case "SUBMIT":
		if line.Request == nil {
			return walRecord{}, fmt.Errorf("submit record requires request")
		}
		request, err := line.Request.decode()
		if err != nil {
			return walRecord{}, err
		}
		record.Request = request
	case "CANCEL":
		if line.OrderID <= 0 {
			return walRecord{}, fmt.Errorf("cancel record requires orderId")
		}
	case "MODIFY":
		if line.Modify == nil {
			return walRecord{}, fmt.Errorf("modify record requires modify")
		}
		price, err := decimal.NewFromString(line.Modify.NewPrice)
		if err != nil {
			return walRecord{}, err
		}
		quantity, err := decimal.NewFromString(line.Modify.NewQuantity)
		if err != nil {
			return walRecord{}, err
		}
		record.Modify = ModifyRequest{
			UserID:      line.Modify.UserID,
			Symbol:      normalizeSymbol(line.Modify.Symbol),
			OrderID:     line.Modify.OrderID,
			NewPrice:    price,
			NewQuantity: quantity,
		}
	default:
		return walRecord{}, fmt.Errorf("unsupported wal operation %s", line.Op)
	}
	return record, nil
}

// decode 把日志里的字符串价格和数量还原成订单请求。
func (stored storedRequest) decode() (OrderRequest, error) {
	quantity, err := decimal.NewFromString(stored.Quantity)
	if err != nil {
		return OrderRequest{}, err
	}
	var price *decimal.Decimal
	if stored.Price != "" {
		parsed, err := decimal.NewFromString(stored.Price)
		if err != nil {
			return OrderRequest{}, err
		}
		price = &parsed
	}
	return NewOrderRequest(
		stored.ClientOrderID,
		stored.UserID,
		stored.Symbol,
		stored.Side,
		OrderType(stored.Type),
		TimeInForce(stored.TimeInForce),
		price,
		quantity,
		stored.AllowExternal,
	)
}
