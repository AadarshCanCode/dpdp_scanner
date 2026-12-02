// Package datamap reads, writes and checks datamap.yaml: where each user's
// personal data lives, how each table links to the user, and how to erase it.
package datamap

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Erase modes for a table.
const (
	EraseDelete    = "delete"    // remove the user's rows
	EraseAnonymize = "anonymize" // keep rows, overwrite personal columns
	EraseSoft      = "soft"      // set a deleted marker and anonymize
	EraseSkip      = "skip"      // leave untouched (export still includes it)
)

// Map is the whole data map file.
type Map struct {
	Version     int               `yaml:"version"`
	GeneratedAt string            `yaml:"generated_at"`
	Dialect     string            `yaml:"dialect"`
	Schema      string            `yaml:"schema,omitempty"`
	Confirmed   bool              `yaml:"confirmed"`
	Subject     Subject           `yaml:"subject"`
	Tables      map[string]*Table `yaml:"tables"`
}

// Subject is the table and key that identify one data principal (a user).
type Subject struct {
	Table string `yaml:"table"`
	Key   string `yaml:"key"`
}

// Table holds what the agent knows about one table.
type Table struct {
	Link             *Link              `yaml:"link,omitempty"`
	Erase            string             `yaml:"erase"`
	SoftDeleteColumn string             `yaml:"soft_delete_column,omitempty"`
	PrimaryKey       []string           `yaml:"primary_key,omitempty"`
	Columns          map[string]*Column `yaml:"columns,omitempty"`
	Note             string             `yaml:"note,omitempty"`
}

// Link says how a table's rows belong to the subject.
//
//	Parent == ""  : Column holds the subject key directly (orders.user_id = users.id)
//	Parent != ""  : Column refers to Parent.ParentColumn, and Parent is linked in turn
//	                (order_items.order_id -> orders.id -> orders.user_id)
type Link struct {
	Column       string `yaml:"column"`
	Parent       string `yaml:"parent,omitempty"`
	ParentColumn string `yaml:"parent_column,omitempty"`
	Guessed      bool   `yaml:"guessed,omitempty"` // from a column name, not a foreign key: check it
}

// Column is a personal-data column.
type Column struct {
	Category string   `yaml:"category"`
	Source   string   `yaml:"source"`
	Match    float64  `yaml:"match"`
	Contains []string `yaml:"contains,omitempty"`
	Type     string   `yaml:"type"`
	Nullable bool     `yaml:"nullable"`
	// AnonymizeTo overrides the value written by anonymize/soft erasure.
	// "NULL" writes NULL; "{tag}" is replaced by a short per-request tag, so
	// values stay unique (e.g. "erased-{tag}@example.invalid").
	AnonymizeTo *string `yaml:"anonymize_to,omitempty"`
}

const header = `# dpdp-scan data map: where personal data lives and how each table links to a user.
#
# Review before use:
#   1. subject: the table and column that identify one user.
#   2. each table's link: how its rows belong to that user. "guessed: true" means
#      it came from a column name, not a foreign key; check it.
#   3. each table's erase mode: delete | anonymize | soft | skip.
#      Use anonymize for rows you must keep (e.g. invoices for tax law); it overwrites
#      the personal columns and, where allowed, unlinks the row from the user.
#      soft needs soft_delete_column and also anonymizes.
#      Anonymize writes NULL, or "" / 0 / a dummy email when the column is NOT NULL.
#      If that breaks a constraint, set anonymize_to on the column ("NULL" or text;
#      "{tag}" becomes a per-request tag, e.g. anonymize_to: "erased-{tag}").
#   4. remove columns that are not personal data; add any the scan missed.
#   5. set confirmed: true once reviewed. Tools that change data should refuse an unconfirmed map.
#
# No sampled values are stored in this file.
`

// Load reads a data map file.
func Load(path string) (*Map, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Map
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if m.Tables == nil {
		m.Tables = map[string]*Table{}
	}
	return &m, nil
}

// Save writes the data map with a review header.
func (m *Map) Save(path string) error {
	var buf bytes.Buffer
	buf.WriteString(header + "\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(m); err != nil {
		return err
	}
	enc.Close()
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// Problem is a validation finding. Errors block requests; warnings do not.
type Problem struct {
	Error   bool
	Message string
}

func (p Problem) String() string {
	if p.Error {
		return "ERROR   " + p.Message
	}
	return "warning " + p.Message
}

// Validate checks the map for mistakes that would make a request wrong or unsafe.
func (m *Map) Validate() []Problem {
	var ps []Problem
	errf := func(f string, a ...any) { ps = append(ps, Problem{true, fmt.Sprintf(f, a...)}) }
	warnf := func(f string, a ...any) { ps = append(ps, Problem{false, fmt.Sprintf(f, a...)}) }

	st, ok := m.Tables[m.Subject.Table]
	switch {
	case m.Subject.Table == "" || m.Subject.Key == "":
		errf("subject.table and subject.key must be set")
	case !ok:
		errf("subject table %q is not in tables", m.Subject.Table)
	case st.Link == nil || st.Link.Column != m.Subject.Key || st.Link.Parent != "":
		errf("subject table %q must have link: {column: %s}", m.Subject.Table, m.Subject.Key)
	}

	for _, name := range m.TableNames() {
		t := m.Tables[name]
		switch t.Erase {
		case EraseDelete, EraseAnonymize, EraseSkip:
		case EraseSoft:
			if t.SoftDeleteColumn == "" {
				errf("%s: erase is soft but soft_delete_column is not set", name)
			}
		default:
			errf("%s: unknown erase mode %q (use delete, anonymize, soft or skip)", name, t.Erase)
		}
		if t.Link == nil {
			if len(t.Columns) > 0 {
				warnf("%s: has personal data but no link to the subject; it is not covered by requests", name)
			}
			continue
		}
		if t.Link.Column == "" {
			errf("%s: link.column is empty", name)
		}
		if t.Link.Parent != "" {
			p, ok := m.Tables[t.Link.Parent]
			if !ok {
				errf("%s: link.parent %q is not in tables", name, t.Link.Parent)
			} else if p.Link == nil {
				errf("%s: parent %q has no link to the subject", name, t.Link.Parent)
			}
			if t.Link.ParentColumn == "" {
				errf("%s: link.parent_column is empty", name)
			}
		}
		if t.Link.Guessed {
			warnf("%s: link on %q was guessed from its name; check it and remove guessed: true", name, t.Link.Column)
		}
		if (t.Erase == EraseAnonymize || t.Erase == EraseSoft) && len(t.Columns) == 0 {
			warnf("%s: erase is %s but no personal columns are listed, so nothing will be overwritten", name, t.Erase)
		}
		// A child table that is kept while its parent is deleted will break the foreign key.
		if t.Link.Parent != "" && (t.Erase == EraseSkip) {
			if p := m.Tables[t.Link.Parent]; p != nil && p.Erase == EraseDelete {
				warnf("%s: erase is skip but its parent %s is deleted; the foreign key may block erasure", name, t.Link.Parent)
			}
		}
	}

	if _, err := m.Depths(); err != nil {
		errf("%v", err)
	}
	if !m.Confirmed {
		warnf("confirmed is false: set confirmed: true once you have reviewed the map")
	}
	return ps
}

// HasErrors reports whether any problem is an error.
func HasErrors(ps []Problem) bool {
	for _, p := range ps {
		if p.Error {
			return true
		}
	}
	return false
}

// TableNames returns table names in sorted order.
func (m *Map) TableNames() []string {
	names := make([]string, 0, len(m.Tables))
	for n := range m.Tables {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Depths returns each linked table's distance from the subject table
// (subject = 0, direct link = 1, one hop through a parent = 2, ...).
func (m *Map) Depths() (map[string]int, error) {
	depth := map[string]int{}
	var visit func(name string, seen map[string]bool) (int, error)
	visit = func(name string, seen map[string]bool) (int, error) {
		if d, ok := depth[name]; ok {
			return d, nil
		}
		if seen[name] {
			return 0, fmt.Errorf("link cycle involving table %s", name)
		}
		seen[name] = true
		t := m.Tables[name]
		if t == nil || t.Link == nil {
			return 0, fmt.Errorf("table %s has no link", name)
		}
		var d int
		switch {
		case name == m.Subject.Table:
			d = 0
		case t.Link.Parent == "":
			d = 1
		default:
			pd, err := visit(t.Link.Parent, seen)
			if err != nil {
				return 0, err
			}
			d = pd + 1
		}
		depth[name] = d
		return d, nil
	}
	for _, n := range m.TableNames() {
		if m.Tables[n].Link == nil {
			continue
		}
		if _, err := visit(n, map[string]bool{}); err != nil {
			return nil, err
		}
	}
	return depth, nil
}

// ProcessingOrder lists linked tables deepest first, so children are changed
// before the parents their foreign keys point to. The subject table is last.
func (m *Map) ProcessingOrder() ([]string, error) {
	depth, err := m.Depths()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(depth))
	for n := range depth {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if depth[names[i]] != depth[names[j]] {
			return depth[names[i]] > depth[names[j]]
		}
		return names[i] < names[j]
	})
	return names, nil
}

// ColumnNames returns a table's personal-data column names, sorted.
func (t *Table) ColumnNames() []string {
	names := make([]string, 0, len(t.Columns))
	for n := range t.Columns {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Describe returns a short human-readable line about a table's link.
func (m *Map) Describe(name string) string {
	t := m.Tables[name]
	if t == nil || t.Link == nil {
		return "not linked"
	}
	if name == m.Subject.Table {
		return "subject (" + t.Link.Column + ")"
	}
	if t.Link.Parent == "" {
		return t.Link.Column + " = " + m.Subject.Table + "." + m.Subject.Key
	}
	return strings.Join([]string{t.Link.Column, "->", t.Link.Parent + "." + t.Link.ParentColumn}, " ")
}
