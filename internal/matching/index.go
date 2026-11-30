// 价格档和两种价格索引：跳表，以及用来对照红黑树顺序的有序切片。

package matching

import (
	"math/rand"
	"sort"
	"time"

	"github.com/shopspring/decimal"
)

const (
	maxSkipLevel        = 32
	skipPromotionChance = 0.5
)

// levelEntry 是遍历价格索引时的一档，带上价格和该档的订单队列。
type levelEntry struct {
	// 这一档的价格。
	price decimal.Decimal
	// 这一档上排队的订单和剩余数量。
	level *priceLevel
}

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

// priceLevel 保存同一价格上的订单。队列按时间先后，先来的先成交。
type priceLevel struct {
	// 本档价格。同一价格只建一档。
	price decimal.Decimal
	// 本档订单，下标 0 是最早进入的挂单。
	queue []*Order
	// 本档尚未成交的数量合计，挂单和成交时维护。
	total decimal.Decimal
}

// newPriceLevel 创建空的价格档，总剩余数量从零开始。
func newPriceLevel(price decimal.Decimal) *priceLevel {
	return &priceLevel{price: price}
}

// add 把订单放到队尾，并把它的剩余数量加进本档合计。
func (p *priceLevel) add(order *Order) {
	p.queue = append(p.queue, order)
	p.total = p.total.Add(order.Remaining)
}

// peek 看队首还没被撤掉的订单，不把它移出队列。
func (p *priceLevel) peek() *Order {
	p.pruneCanceledHead()
	if len(p.queue) == 0 {
		return nil
	}
	return p.queue[0]
}

// poll 取走队首订单。前面若有已撤销订单会先丢掉。
func (p *priceLevel) poll() *Order {
	p.pruneCanceledHead()
	if len(p.queue) == 0 {
		return nil
	}
	order := p.queue[0]
	p.queue = p.queue[1:]
	if order.Status != StatusCanceled {
		p.total = p.total.Sub(order.Remaining)
	}
	return order
}

// decrease 从本档剩余合计里减去刚成交的数量。
func (p *priceLevel) decrease(quantity decimal.Decimal) {
	p.total = p.total.Sub(quantity)
}

// remove 按订单号删掉一笔订单，并扣掉它当时的剩余数量。
func (p *priceLevel) remove(orderID int64) bool {
	for i, order := range p.queue {
		if order.OrderID == orderID {
			p.queue = append(p.queue[:i], p.queue[i+1:]...)
			p.total = p.total.Sub(order.Remaining)
			return true
		}
	}
	return false
}

// totalQuantity 返回这一档还能成交的数量。
func (p *priceLevel) totalQuantity() decimal.Decimal {
	p.pruneCanceledHead()
	return p.total
}

// isEmpty 表示队列里已经没有订单。
func (p *priceLevel) isEmpty() bool {
	p.pruneCanceledHead()
	return len(p.queue) == 0
}

// pruneCanceledHead 丢掉队首已经撤销的订单，避免撮合看见过期挂单。
func (p *priceLevel) pruneCanceledHead() {
	for len(p.queue) > 0 && p.queue[0].Status == StatusCanceled {
		p.queue = p.queue[1:]
	}
}

// newPriceIndex 按索引类型创建价格索引。红黑树模式用有序切片，其余用跳表。
func newPriceIndex(kind IndexType, cmp func(a, b decimal.Decimal) int) priceIndex {
	if kind == IndexTree {
		return &orderedIndex{cmp: cmp}
	}
	return newSkipList(cmp)
}

// skipNode 是跳表的一层节点，保存价格、订单档，以及向上层的前进指针。
type skipNode struct {
	// 节点对应的价格。头节点不放真实价格。
	price decimal.Decimal
	// 该价格上的订单队列。
	level *priceLevel
	// 每一层指向右侧下一个节点，下标 0 是最底层的全序。
	next []*skipNode
}

// skipList 按给定比较器排列价格。最高 32 层，每一层约有一半节点会晋升。
type skipList struct {
	// 价格比较器。买盘从高到低，卖盘从低到高。
	cmp func(a, b decimal.Decimal) int
	// 决定新节点层数的随机源。
	rnd *rand.Rand
	// 不存放订单的哨兵头，所有层都从它出发。
	head *skipNode
	// 当前实际用到的最高层，从 1 开始。
	level int
	// 索引里的价格档数量。
	size int
}

// newSkipList 创建只有哨兵头的空跳表。
func newSkipList(cmp func(a, b decimal.Decimal) int) *skipList {
	return &skipList{
		cmp:   cmp,
		rnd:   rand.New(rand.NewSource(time.Now().UnixNano())),
		head:  &skipNode{next: make([]*skipNode, maxSkipLevel)},
		level: 1,
	}
}

// isEmpty 表示跳表里还没有任何价格档。
func (s *skipList) isEmpty() bool {
	return s.size == 0
}

// first 返回当前最优价格及其订单档。买盘是最高买价，卖盘是最低卖价。
func (s *skipList) first() (decimal.Decimal, *priceLevel, bool) {
	node := s.head.next[0]
	if node == nil {
		return decimal.Decimal{}, nil, false
	}
	return node.price, node.level, true
}

// get 按价格查找订单档，没有则返回 nil。
func (s *skipList) get(price decimal.Decimal) *priceLevel {
	node := s.find(price)
	if node == nil {
		return nil
	}
	return node.level
}

// getOrCreate 返回该价格的订单档，不存在就按随机层数插入新节点。
func (s *skipList) getOrCreate(price decimal.Decimal) *priceLevel {
	update := s.predecessors(price)
	candidate := update[0].next[0]
	if candidate != nil && s.cmp(candidate.price, price) == 0 {
		return candidate.level
	}

	nodeLevel := s.randomLevel()
	if nodeLevel > s.level {
		for i := s.level; i < nodeLevel; i++ {
			update[i] = s.head
		}
		s.level = nodeLevel
	}

	level := newPriceLevel(price)
	node := &skipNode{price: price, level: level, next: make([]*skipNode, nodeLevel)}
	for i := 0; i < nodeLevel; i++ {
		node.next[i] = update[i].next[i]
		update[i].next[i] = node
	}
	s.size++
	return level
}

// remove 从每一层摘掉这个价格，并降低已经空出来的层数。
func (s *skipList) remove(price decimal.Decimal) {
	update := s.predecessors(price)
	candidate := update[0].next[0]
	if candidate == nil || s.cmp(candidate.price, price) != 0 {
		return
	}
	for i := 0; i < s.level; i++ {
		if update[i].next[i] != candidate {
			break
		}
		update[i].next[i] = candidate.next[i]
	}
	for s.level > 1 && s.head.next[s.level-1] == nil {
		s.level--
	}
	s.size--
}

// entries 沿最底层从优到劣列出全部价格档。
func (s *skipList) entries() []levelEntry {
	entries := make([]levelEntry, 0, s.size)
	for node := s.head.next[0]; node != nil; node = node.next[0] {
		entries = append(entries, levelEntry{price: node.price, level: node.level})
	}
	return entries
}

// find 沿跳表定位价格相等的节点，找不到返回 nil。
func (s *skipList) find(price decimal.Decimal) *skipNode {
	current := s.head
	for i := s.level - 1; i >= 0; i-- {
		for current.next[i] != nil && s.cmp(current.next[i].price, price) < 0 {
			current = current.next[i]
		}
	}
	current = current.next[0]
	if current != nil && s.cmp(current.price, price) == 0 {
		return current
	}
	return nil
}

// predecessors 找出每一层里、紧挨在该价格左边的节点，供插入和删除使用。
func (s *skipList) predecessors(price decimal.Decimal) []*skipNode {
	update := make([]*skipNode, maxSkipLevel)
	current := s.head
	for i := s.level - 1; i >= 0; i-- {
		for current.next[i] != nil && s.cmp(current.next[i].price, price) < 0 {
			current = current.next[i]
		}
		update[i] = current
	}
	return update
}

// randomLevel 以约二分之一的概率逐层晋升，最高不超过 32 层。
func (s *skipList) randomLevel() int {
	level := 1
	for level < maxSkipLevel && s.rnd.Float64() < skipPromotionChance {
		level++
	}
	return level
}

// orderedIndex is the teaching stand-in for Java's TreeMap price index.
// Iteration order follows the same comparator: bids high to low, asks low to high.
type orderedIndex struct {
	// 与跳表相同的价格比较器，保证两种索引顺序一致。
	cmp func(a, b decimal.Decimal) int
	// 已经按比较器排好的价格。
	keys []decimal.Decimal
	// 与 keys 下标对齐的价格档。
	levels []*priceLevel
}

// isEmpty 表示有序索引里还没有价格。
func (o *orderedIndex) isEmpty() bool {
	return len(o.keys) == 0
}

// first 返回排序后的第一档，也就是当前最优价。
func (o *orderedIndex) first() (decimal.Decimal, *priceLevel, bool) {
	if len(o.keys) == 0 {
		return decimal.Decimal{}, nil, false
	}
	return o.keys[0], o.levels[0], true
}

// get 用二分查找价格，没有则返回 nil。
func (o *orderedIndex) get(price decimal.Decimal) *priceLevel {
	i, ok := o.indexOf(price)
	if !ok {
		return nil
	}
	return o.levels[i]
}

// getOrCreate 找到价格档；没有则按比较器插入，保持价格有序。
func (o *orderedIndex) getOrCreate(price decimal.Decimal) *priceLevel {
	i, ok := o.indexOf(price)
	if ok {
		return o.levels[i]
	}
	o.keys = insertDecimal(o.keys, i, price)
	level := newPriceLevel(price)
	o.levels = insertLevel(o.levels, i, level)
	return level
}

// remove 删除该价格以及对应的订单档。
func (o *orderedIndex) remove(price decimal.Decimal) {
	i, ok := o.indexOf(price)
	if !ok {
		return
	}
	o.keys = append(o.keys[:i], o.keys[i+1:]...)
	o.levels = append(o.levels[:i], o.levels[i+1:]...)
}

// entries 按当前排序返回全部价格档。
func (o *orderedIndex) entries() []levelEntry {
	entries := make([]levelEntry, len(o.keys))
	for i := range o.keys {
		entries[i] = levelEntry{price: o.keys[i], level: o.levels[i]}
	}
	return entries
}

// indexOf 二分查找价格的下标。第二个返回值表示是否已经存在。
func (o *orderedIndex) indexOf(price decimal.Decimal) (int, bool) {
	i := sort.Search(len(o.keys), func(i int) bool {
		return o.cmp(o.keys[i], price) >= 0
	})
	if i < len(o.keys) && o.cmp(o.keys[i], price) == 0 {
		return i, true
	}
	return i, false
}

// insertDecimal 在切片的指定位置插入一个价格。
func insertDecimal(values []decimal.Decimal, i int, price decimal.Decimal) []decimal.Decimal {
	next := make([]decimal.Decimal, len(values)+1)
	copy(next, values[:i])
	next[i] = price
	copy(next[i+1:], values[i:])
	return next
}

// insertLevel 在切片的指定位置插入一个价格档，下标与价格切片对齐。
func insertLevel(values []*priceLevel, i int, level *priceLevel) []*priceLevel {
	next := make([]*priceLevel, len(values)+1)
	copy(next, values[:i])
	next[i] = level
	copy(next[i+1:], values[i:])
	return next
}

// naturalPrice 让小价格排在前面，用于卖盘。
func naturalPrice(a, b decimal.Decimal) int { return a.Cmp(b) }

// reversePrice 让大价格排在前面，用于买盘。
func reversePrice(a, b decimal.Decimal) int { return b.Cmp(a) }
