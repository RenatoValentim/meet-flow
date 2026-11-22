//go:build ruleguard

package gorules

import "github.com/quasilyte/go-ruleguard/dsl"

func magicStringComparison(m dsl.Matcher) {
	m.Match(`$x == $literal`, `$literal == $x`, `$x != $literal`, `$literal != $x`).
		Where(m["literal"].Text.Matches("^(\"..*\"|`.+`)$")).
		Report(`compare against a named constant instead of the magic string $literal`)
}

func magicStringCase(m dsl.Matcher) {
	m.Match(`switch $_ { $*_ }`, `switch $_; $_ { $*_ }`).
		Where(m["$$"].Text.Matches("(?m)^\\s*case\\s+(?:[^:\\n]*,\\s*)?(?:\"[^\"]+\"|`[^`]+`)")).
		Report(`switch on named constants instead of magic strings`)
}
