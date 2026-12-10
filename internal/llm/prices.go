package llm

import "strings"

// PricesDate is when the price table below was taken from Anthropic's list prices. A cost
// computed from it is shown as "about": prices change, and a model not in the table has none.
const PricesDate = "2026-11-03"

// price is per million tokens in US dollars: input, output, cache read; a cache write (5
// minutes) is 1.25 times the input.
type price struct{ in, out, read float64 }

var anthropicPrices = map[string]price{
	"claude-fable-5-2":  {8, 40, 0.20},
	"claude-fable-5-1":  {10, 50, 1.00},
	"claude-fable-5":    {10, 50, 1.00},
	"claude-opus-5-5":   {4, 20, 0.20},
	"claude-opus-5":     {5, 25, 0.50},
	"claude-opus-4-8":   {5, 25, 0.50},
	"claude-opus-4-7":   {5, 25, 0.50},
	"claude-opus-4-6":   {5, 25, 0.50},
	"claude-sonnet-5-5": {2, 10, 0.10},
	"claude-sonnet-5":   {2, 10, 0.20},
	"claude-sonnet-4-6": {3, 15, 0.30},
	"claude-haiku-5-5":  {0.10, 0.50, 0.01},
	"claude-haiku-4-5":  {1, 5, 0.10},
}

// Cost answers what a usage cost: the provider's own figure when it gave one (exact), else for
// Anthropic's models from the table (approx true), else nil.
func Cost(kind, model string, u Usage) (cost *float64, approx bool) {
	if u.Cost != nil {
		return u.Cost, false
	}
	if kind != KindAnthropic {
		return nil, false
	}
	p, ok := anthropicPrices[strings.TrimSpace(model)]
	if !ok {
		return nil, false
	}
	c := (float64(u.Input)*p.in + float64(u.Output)*p.out + float64(u.CacheRead)*p.read + float64(u.CacheWrite)*p.in*1.25) / 1e6
	return &c, true
}
