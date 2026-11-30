package matching

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrQueueFull     = errors.New("symbol engine command queue is full")
	ErrEngineStopped = errors.New("symbol engine is stopped")
	ErrSymbolEngine  = errors.New("command symbol does not match this symbol engine")
)

type CommandTimeoutError struct {
	Timeout time.Duration
}

func (e *CommandTimeoutError) Error() string {
	return fmt.Sprintf("matching command timed out after %dms; retry with the same clientOrderId to avoid duplicate orders", e.Timeout.Milliseconds())
}

type SettlementError struct {
	Cause error
}

func (e *SettlementError) Error() string {
	return "order matched but asset settlement failed; the reservation remains frozen for recovery: " + e.Cause.Error()
}

func (e *SettlementError) Unwrap() error { return e.Cause }

type EngineStats struct {
	Symbol             string
	Running            bool
	HealthStatus       string
	HealthReasons      []string
	QueueSize          int
	QueueCapacity      int
	RejectedTasks      int64
	ProcessedTasks     int64
	FailedTasks        int64
	P95Micros          int64
	LastProcessedAt    time.Time
	LastFailureMessage string
}

type Engine struct {
	symbol    string
	queue     chan engineJob
	capacity  int
	stop      chan struct{}
	done      chan struct{}
	mu        sync.Mutex
	running   bool
	latency   latencyWindow
	submitted atomic.Int64
	processed atomic.Int64
	rejected  atomic.Int64
	failed    atomic.Int64
	lastFail  atomic.Value
	lastAt    atomic.Value
	maxQueue  atomic.Int64
}

type engineJob struct {
	fn   func() (any, error)
	resp chan jobResult
}

type jobResult struct {
	val any
	err error
}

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
		latency:  newLatencyWindow(512),
	}
	go engine.loop()
	return engine
}

func (e *Engine) Symbol() string { return e.symbol }

func (e *Engine) Call(symbol string, timeout time.Duration, fn func() (any, error)) (any, error) {
	if normalizeSymbol(symbol) != e.symbol {
		e.rejected.Add(1)
		return nil, ErrSymbolEngine
	}
	resp := make(chan jobResult, 1)
	job := engineJob{fn: fn, resp: resp}

	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		e.rejected.Add(1)
		return nil, ErrEngineStopped
	}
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
}

func (e *Engine) Stats() EngineStats {
	queueSize := len(e.queue)
	p95 := e.latency.percentile(95)
	reasons := make([]string, 0)
	status := "OK"
	e.mu.Lock()
	running := e.running
	e.mu.Unlock()
	var lastFail string
	if value := e.lastFail.Load(); value != nil {
		lastFail, _ = value.(string)
	}
	var lastAt time.Time
	if value := e.lastAt.Load(); value != nil {
		lastAt, _ = value.(time.Time)
	}
	utilization := 0
	if e.capacity > 0 {
		utilization = queueSize * 10_000 / e.capacity
		if utilization > 10_000 {
			utilization = 10_000
		}
	}
	if !running {
		return EngineStats{
			Symbol: e.symbol, Running: false, HealthStatus: "STOPPED", HealthReasons: []string{"engine is stopped"},
			QueueSize: queueSize, QueueCapacity: e.capacity, RejectedTasks: e.rejected.Load(),
			ProcessedTasks: e.processed.Load(), FailedTasks: e.failed.Load(), P95Micros: p95,
			LastProcessedAt: lastAt, LastFailureMessage: lastFail,
		}
	}
	if utilization >= 9_000 {
		reasons = append(reasons, "queue utilization is above 90%")
	}
	if p95 >= 500_000 {
		reasons = append(reasons, "p95 task duration is above 500ms")
	}
	if lastFail != "" {
		reasons = append(reasons, "last task failed: "+lastFail)
	}
	if len(reasons) > 0 {
		status = "DEGRADED"
	} else {
		if utilization >= 7_000 {
			reasons = append(reasons, "queue utilization is above 70%")
		}
		if p95 >= 100_000 {
			reasons = append(reasons, "p95 task duration is above 100ms")
		}
		if len(reasons) > 0 {
			status = "BUSY"
		}
	}
	return EngineStats{
		Symbol: e.symbol, Running: true, HealthStatus: status, HealthReasons: reasons,
		QueueSize: queueSize, QueueCapacity: e.capacity, RejectedTasks: e.rejected.Load(),
		ProcessedTasks: e.processed.Load(), FailedTasks: e.failed.Load(), P95Micros: p95,
		LastProcessedAt: lastAt, LastFailureMessage: lastFail,
	}
}

func (e *Engine) Close() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		<-e.done
		return
	}
	e.running = false
	close(e.stop)
	e.mu.Unlock()
	<-e.done
}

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

func (e *Engine) execute(job engineJob) {
	started := time.Now()
	val, err := job.fn()
	elapsed := time.Since(started)
	e.latency.record(elapsed)
	e.lastAt.Store(time.Now())
	e.processed.Add(1)
	if err != nil {
		e.failed.Add(1)
		e.lastFail.Store(err.Error())
	} else {
		e.lastFail.Store("")
	}
	job.resp <- jobResult{val: val, err: err}
}

type latencyWindow struct {
	mu       sync.Mutex
	samples  []time.Duration
	index    int
	count    int
	capacity int
}

func newLatencyWindow(capacity int) latencyWindow {
	return latencyWindow{samples: make([]time.Duration, capacity), capacity: capacity}
}

func (w *latencyWindow) record(duration time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.samples[w.index] = duration
	w.index = (w.index + 1) % w.capacity
	if w.count < w.capacity {
		w.count++
	}
}

func (w *latencyWindow) percentile(percentile int) int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.count == 0 {
		return 0
	}
	values := append([]time.Duration(nil), w.samples[:w.count]...)
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	index := int(float64(len(values))*float64(percentile)/100.0+0.999999) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(values) {
		index = len(values) - 1
	}
	return values[index].Microseconds()
}
