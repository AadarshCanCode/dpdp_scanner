package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vnigoated/dpdp_scanner/datamap"
	"github.com/vnigoated/dpdp_scanner/db"
	"github.com/vnigoated/dpdp_scanner/demo"
)

// scanDemo creates the demo shop and scans it. Set DPDP_TEST_DSN to run against
// Postgres or MySQL instead of SQLite (the demo tables are dropped and recreated).
func scanDemo(t *testing.T) (*datamap.Map, *db.Conn) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	dsn := os.Getenv("DPDP_TEST_DSN")
	if dsn == "" {
		dsn = "sqlite://" + filepath.ToSlash(filepath.Join(dir, "shop.db"))
	}
	conn, err := db.Open(dsn, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := demo.Create(ctx, conn, true); err != nil {
		t.Fatal(err)
	}
	res, err := Run(ctx, conn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// The map must survive a save and load.
	p := filepath.Join(dir, "datamap.yaml")
	if err := res.Map.Save(p); err != nil {
		t.Fatal(err)
	}
	m, err := datamap.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return m, conn
}

func TestScanFindsDemoData(t *testing.T) {
	m, _ := scanDemo(t)
	if m.Subject.Table != "users" || m.Subject.Key != "id" {
		t.Fatalf("subject = %+v, want users.id", m.Subject)
	}
	want := map[string]string{
		"users.full_name":               "name",
		"users.email":                   "email",
		"users.phone":                   "phone",
		"users.pan":                     "pan",
		"users.aadhaar":                 "aadhaar",
		"users.dob":                     "date_of_birth",
		"users.gender":                  "gender",
		"addresses.line1":               "address",
		"addresses.pincode":             "pincode",
		"orders.payment_upi":            "upi_id",
		"support_tickets.message":       "free_text",
		"login_events.ip_address":       "ip_address",
		"marketing_leads.contact_email": "email",
	}
	for k, cat := range want {
		tn, cn, _ := strings.Cut(k, ".")
		tbl := m.Tables[tn]
		if tbl == nil || tbl.Columns[cn] == nil {
			t.Errorf("%s not found by scan", k)
			continue
		}
		if got := tbl.Columns[cn].Category; got != cat {
			t.Errorf("%s category = %s, want %s", k, got, cat)
		}
	}
	if _, ok := m.Tables["products"]; ok {
		t.Error("products has no personal data and no link; it should not be in the map")
	}
	checkLink := func(table, col, parent string, guessed bool) {
		l := m.Tables[table].Link
		if l == nil || l.Column != col || l.Parent != parent || l.Guessed != guessed {
			t.Errorf("%s link = %+v, want column=%s parent=%q guessed=%v", table, l, col, parent, guessed)
		}
	}
	checkLink("addresses", "user_id", "", false)
	checkLink("orders", "user_id", "", false)
	checkLink("order_items", "order_id", "orders", false)
	checkLink("support_tickets", "customer_id", "", true)
	checkLink("login_events", "user_id", "", false)
	if m.Tables["marketing_leads"].Link != nil {
		t.Error("marketing_leads has no link to users")
	}
	if m.Confirmed {
		t.Error("a fresh scan must not be confirmed")
	}
	order, err := m.ProcessingOrder()
	if err != nil || order[0] != "order_items" || order[len(order)-1] != "users" {
		t.Errorf("processing order = %v, %v", order, err)
	}
}

func TestCheckMap(t *testing.T) {
	m, conn := scanDemo(t)
	ctx := context.Background()
	if err := CheckMap(ctx, conn, m); err != nil {
		t.Fatalf("fresh map should match the database: %v", err)
	}
	m.Tables["users"].Columns["nickname"] = &datamap.Column{Category: "name"}
	err := CheckMap(ctx, conn, m)
	if err == nil || !strings.Contains(err.Error(), "users.nickname") {
		t.Fatalf("expected a missing-column error, got %v", err)
	}
}

func TestSubjectOverride(t *testing.T) {
	_, conn := scanDemo(t)
	res, err := Run(context.Background(), conn, Options{SubjectTable: "addresses"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Map.Subject.Table != "addresses" || res.Map.Subject.Key != "id" {
		t.Fatalf("subject = %+v", res.Map.Subject)
	}
	if _, err := Run(context.Background(), conn, Options{SubjectTable: "nope"}); err == nil {
		t.Fatal("unknown subject table should fail")
	}
}
