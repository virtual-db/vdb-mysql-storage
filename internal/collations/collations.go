// Package collations holds which collations are proven for order and for
// equality (implementation plan doc 12 §4.3, D-59, D-62). The engine supplies
// the lists. Columns without a collation (numbers, dates, binary strings) and
// binary collations are always proven.
package collations

import "strings"

// Proven answers whether a collation is proven on one release.
type Proven struct {
	order, equality map[string]bool
}

// New returns the proven collations of the given lists.
func New(order, equality []string) *Proven {
	p := &Proven{order: map[string]bool{}, equality: map[string]bool{}}
	for _, c := range order {
		p.order[strings.ToLower(c)] = true
	}
	for _, c := range equality {
		p.equality[strings.ToLower(c)] = true
	}
	return p
}

// Assume treats collations as proven for order and equality, whatever the
// release's entry says. It is for the collation proof suite only, which must
// read the engine's image order and equality of a collation before it is
// proven (vdb-mysql-engine#11, VDB_COLLATIONS_UNDER_TEST).
func (p *Proven) Assume(colls []string) *Proven {
	for _, c := range colls {
		p.order[strings.ToLower(c)] = true
		p.equality[strings.ToLower(c)] = true
	}
	return p
}

func binary(c string) bool {
	c = strings.ToLower(c)
	return c == "" || c == "binary" || strings.HasSuffix(c, "_bin")
}

// Order reports whether image order equals ORDER BY order for a collation.
func (p *Proven) Order(c string) bool { return binary(c) || p.order[strings.ToLower(c)] }

// Equality reports whether image equality equals = for a collation.
func (p *Proven) Equality(c string) bool { return binary(c) || p.equality[strings.ToLower(c)] }
