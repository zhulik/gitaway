//go:build ruleguard

package gorules

import "github.com/quasilyte/go-ruleguard/dsl"

func interfaceAssertion(m dsl.Matcher) {
	m.Match(`var _ $iface = $impl`).
		Report(`do not use compile-time interface assertions`)
}
