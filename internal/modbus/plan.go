package modbus

import (
	"cmp"
	"slices"
)

// Span is a run of bits or registers that one value takes.
type Span struct {
	Function Function
	Address  uint16
	Quantity uint16
}

// Block is one request that covers several spans.
type Block struct {
	Span
	// Members are the indices of the spans it covers.
	Members []int
}

// Limits bound how spans are merged. Zero values take the protocol's limits and
// no gap.
type Limits struct {
	// MaxGap is how many unwanted bits or registers a request may read to join
	// two spans. Some instruments answer an exception for unmapped addresses.
	MaxGap       int
	MaxRegisters int
	MaxBits      int
}

// Plan merges the wanted spans of one unit into as few read requests as the
// limits allow. Spans of different functions are never merged, and a span is
// never split.
func Plan(spans []Span, l Limits) []Block {
	if l.MaxRegisters <= 0 || l.MaxRegisters > MaxReadRegisters {
		l.MaxRegisters = MaxReadRegisters
	}
	if l.MaxBits <= 0 || l.MaxBits > MaxReadBits {
		l.MaxBits = MaxReadBits
	}
	order := make([]int, len(spans))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Or(cmp.Compare(spans[a].Function, spans[b].Function), cmp.Compare(spans[a].Address, spans[b].Address))
	})
	var out []Block
	for _, i := range order {
		s := spans[i]
		limit := l.MaxRegisters
		if s.Function.Bits() {
			limit = l.MaxBits
		}
		if n := len(out); n > 0 && out[n-1].Function == s.Function {
			b := &out[n-1]
			end := int(b.Address) + int(b.Quantity)
			merged := max(end, int(s.Address)+int(s.Quantity)) - int(b.Address)
			if int(s.Address)-end <= l.MaxGap && merged <= limit {
				b.Quantity = uint16(merged)
				b.Members = append(b.Members, i)
				continue
			}
		}
		out = append(out, Block{Span: s, Members: []int{i}})
	}
	return out
}
