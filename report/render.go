package report

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"io"
	"strconv"
	"strings"

	"github.com/vnigoated/dpdp_scanner/db"
)

//go:embed template.html
var pageSource string

var page = template.Must(template.New("report").Funcs(template.FuncMap{
	"rows":        formatRows,
	"join":        func(xs []string) string { return strings.Join(xs, ", ") },
	"statusLabel": statusLabel,
	"guessed": func(ts []TableRef, name string) bool {
		for _, t := range ts {
			if t.Table == name {
				return true
			}
		}
		return false
	},
}).Parse(pageSource))

// HTML writes the report as one self-contained HTML page.
func (r *Report) HTML(w io.Writer) error { return page.Execute(w, r) }

// JSON writes the report as indented JSON.
func (r *Report) JSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func statusLabel(s string) string {
	switch s {
	case OK:
		return "OK"
	case Warn:
		return "Check"
	case Gap:
		return "Gap"
	default:
		return "Can't tell"
	}
}

// formatRows prints a row count with Indian digit grouping (12,34,567),
// and "10,00,000+" for tables counted up to the cap.
func formatRows(n int64) string {
	if n > db.RowCap {
		return groupIN(db.RowCap) + "+"
	}
	return groupIN(n)
}

func groupIN(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, ",") + "," + tail
}
