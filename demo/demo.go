// Package demo creates a small fake Indian D2C shop database for trying the
// agent and for tests. All people and numbers in it are made up.
package demo

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/vnigoated/dpdp_scanner/db"
	"github.com/vnigoated/dpdp_scanner/detect"
)

// Tables in creation order (parents before children).
var Tables = []string{"users", "products", "addresses", "orders", "order_items", "support_tickets", "login_events", "marketing_leads"}

func ddl(d db.Dialect) []string {
	q := d.Quote
	text := "TEXT"
	return []string{
		`CREATE TABLE ` + q("users") + ` (
			id INTEGER PRIMARY KEY,
			full_name VARCHAR(100) NOT NULL,
			email VARCHAR(255) NOT NULL UNIQUE,
			phone VARCHAR(20),
			pan VARCHAR(10),
			aadhaar VARCHAR(14),
			dob DATE,
			gender VARCHAR(10),
			created_at TIMESTAMP NULL,
			deleted_at TIMESTAMP NULL)`,
		`CREATE TABLE ` + q("products") + ` (
			id INTEGER PRIMARY KEY,
			name VARCHAR(100) NOT NULL,
			description ` + text + `,
			price DECIMAL(10,2) NOT NULL)`,
		`CREATE TABLE ` + q("addresses") + ` (
			id INTEGER PRIMARY KEY,
			user_id INTEGER NOT NULL,
			line1 VARCHAR(255),
			city VARCHAR(100),
			pincode VARCHAR(6),
			FOREIGN KEY (user_id) REFERENCES ` + q("users") + `(id))`,
		`CREATE TABLE ` + q("orders") + ` (
			id INTEGER PRIMARY KEY,
			user_id INTEGER NULL,
			total DECIMAL(10,2) NOT NULL,
			payment_upi VARCHAR(100),
			created_at TIMESTAMP NULL,
			FOREIGN KEY (user_id) REFERENCES ` + q("users") + `(id))`,
		`CREATE TABLE ` + q("order_items") + ` (
			id INTEGER PRIMARY KEY,
			order_id INTEGER NOT NULL,
			product_id INTEGER NOT NULL,
			qty INTEGER NOT NULL,
			FOREIGN KEY (order_id) REFERENCES ` + q("orders") + `(id),
			FOREIGN KEY (product_id) REFERENCES ` + q("products") + `(id))`,
		// No foreign key on purpose: support tools often store the customer ID loosely.
		`CREATE TABLE ` + q("support_tickets") + ` (
			id INTEGER PRIMARY KEY,
			customer_id INTEGER,
			message ` + text + `,
			status VARCHAR(20))`,
		`CREATE TABLE ` + q("login_events") + ` (
			id INTEGER PRIMARY KEY,
			user_id INTEGER NOT NULL,
			ip_address VARCHAR(45),
			at TIMESTAMP NULL,
			FOREIGN KEY (user_id) REFERENCES ` + q("users") + `(id))`,
		// Personal data with no link to users: the scanner should flag it as not covered.
		`CREATE TABLE ` + q("marketing_leads") + ` (
			id INTEGER PRIMARY KEY,
			contact_email VARCHAR(255),
			source VARCHAR(50))`,
	}
}

var (
	firstNames = []string{"Aarav", "Diya", "Ishaan", "Ananya", "Vihaan", "Saanvi", "Arjun", "Meera", "Kabir", "Riya", "Rohan", "Priya", "Aditya", "Neha", "Karan", "Pooja", "Siddharth", "Kavya", "Nikhil", "Tara"}
	lastNames  = []string{"Sharma", "Patel", "Iyer", "Reddy", "Nair", "Gupta", "Kulkarni", "Deshpande", "Singh", "Das", "Menon", "Joshi", "Rao", "Bose", "Khan"}
	cities     = []string{"Pune", "Bengaluru", "Mumbai", "Hyderabad", "Chennai", "Delhi", "Kolkata", "Ahmedabad"}
	streets    = []string{"MG Road", "FC Road", "Linking Road", "Brigade Road", "Park Street", "Baner Road", "Anna Salai"}
	banks      = []string{"okhdfcbank", "oksbi", "okicici", "ybl", "paytm", "axl"}
	products   = [][2]string{
		{"Cotton kurta", "Hand block printed cotton kurta, size M"},
		{"Steel bottle", "Steel bottle 1 litre, keeps water cold for 12 hours"},
		{"Masala chai pack", "Assam tea with cardamom and ginger, 250 g"},
		{"Yoga mat", "Natural rubber yoga mat, 6 mm"},
		{"Brass diya set", "Set of 4 handmade brass diyas"},
	}
	ticketText = []string{
		"Where is my order? It has been ten days since I paid.",
		"Order arrived damaged, need a replacement quickly please.",
		"Wrong size delivered, please arrange an exchange.",
		"Refund not received yet for the cancelled order.",
	}
)

// Seed counts.
const Users = 40

// Create builds the demo tables and fills them with fake data. With reset,
// existing demo tables are dropped first.
func Create(ctx context.Context, c *db.Conn, reset bool) error {
	if reset {
		for i := len(Tables) - 1; i >= 0; i-- {
			if _, err := c.DB.ExecContext(ctx, "DROP TABLE IF EXISTS "+c.Q(Tables[i])); err != nil {
				return err
			}
		}
	}
	for _, s := range ddl(c.Dialect) {
		if _, err := c.DB.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("creating tables (use --reset to replace existing ones): %w", err)
		}
	}
	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r := rand.New(rand.NewSource(7))
	ins := func(table string, cols []string, vals ...any) error {
		marks := make([]string, len(cols))
		qc := make([]string, len(cols))
		for i := range cols {
			marks[i] = c.Dialect.Placeholder(i + 1)
			qc[i] = c.Q(cols[i])
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO "+c.Q(table)+" ("+strings.Join(qc, ", ")+") VALUES ("+strings.Join(marks, ", ")+")", vals...)
		if err != nil {
			return fmt.Errorf("insert into %s: %w", table, err)
		}
		return nil
	}
	digits := func(n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteByte(byte('0' + r.Intn(10)))
		}
		return b.String()
	}
	letters := func(n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteByte(byte('A' + r.Intn(26)))
		}
		return b.String()
	}
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	for i, p := range products {
		if err := ins("products", []string{"id", "name", "description", "price"}, i+1, p[0], p[1], 199.0+float64(i*150)); err != nil {
			return err
		}
	}
	var addrID, orderID, itemID, ticketID, loginID, leadID int
	for u := 1; u <= Users; u++ {
		fn, ln := firstNames[r.Intn(len(firstNames))], lastNames[r.Intn(len(lastNames))]
		email := fmt.Sprintf("%s.%s%d@example.com", strings.ToLower(fn), strings.ToLower(ln), u)
		phone := fmt.Sprintf("%c%s", "6789"[r.Intn(4)], digits(9))
		if u%3 == 0 {
			phone = "+91 " + phone[:5] + " " + phone[5:]
		}
		pan := letters(3) + "P" + string(ln[0]) + digits(4) + letters(1)
		a11 := fmt.Sprintf("%d%s", 2+r.Intn(8), digits(10))
		a := a11 + string(detect.VerhoeffDigit(a11))
		aadhaar := a[:4] + " " + a[4:8] + " " + a[8:]
		dob := fmt.Sprintf("%d-%02d-%02d", 1975+r.Intn(30), 1+r.Intn(12), 1+r.Intn(28))
		gender := []string{"female", "male", "other"}[r.Intn(3)]
		created := base.Add(time.Duration(u) * 37 * time.Hour)
		if err := ins("users", []string{"id", "full_name", "email", "phone", "pan", "aadhaar", "dob", "gender", "created_at"},
			u, fn+" "+ln, email, phone, pan, aadhaar, dob, gender, created); err != nil {
			return err
		}
		for k := 0; k < 1+r.Intn(2); k++ {
			addrID++
			line := fmt.Sprintf("Flat %d, %s", 1+r.Intn(900), streets[r.Intn(len(streets))])
			pin := fmt.Sprintf("%d%s", 1+r.Intn(8), digits(5))
			if err := ins("addresses", []string{"id", "user_id", "line1", "city", "pincode"}, addrID, u, line, cities[r.Intn(len(cities))], pin); err != nil {
				return err
			}
		}
		for k := 0; k < 1+r.Intn(3); k++ {
			orderID++
			upi := fmt.Sprintf("%s%d@%s", strings.ToLower(fn), r.Intn(100), banks[r.Intn(len(banks))])
			if err := ins("orders", []string{"id", "user_id", "total", "payment_upi", "created_at"},
				orderID, u, float64(200+r.Intn(5000)), upi, created.Add(time.Duration(k+1)*72*time.Hour)); err != nil {
				return err
			}
			for j := 0; j < 1+r.Intn(3); j++ {
				itemID++
				if err := ins("order_items", []string{"id", "order_id", "product_id", "qty"}, itemID, orderID, 1+r.Intn(len(products)), 1+r.Intn(3)); err != nil {
					return err
				}
			}
		}
		if u%2 == 0 {
			ticketID++
			msg := ticketText[r.Intn(len(ticketText))]
			if u%4 == 0 {
				msg += " Call me on " + phone + "."
			}
			if err := ins("support_tickets", []string{"id", "customer_id", "message", "status"}, ticketID, u, msg, "open"); err != nil {
				return err
			}
		}
		for k := 0; k < 2; k++ {
			loginID++
			ip := fmt.Sprintf("49.%d.%d.%d", 32+r.Intn(200), r.Intn(255), 1+r.Intn(254))
			if err := ins("login_events", []string{"id", "user_id", "ip_address", "at"}, loginID, u, ip, created.Add(time.Duration(k)*time.Hour)); err != nil {
				return err
			}
		}
	}
	for i := 0; i < 10; i++ {
		leadID++
		if err := ins("marketing_leads", []string{"id", "contact_email", "source"}, leadID, fmt.Sprintf("lead%d@example.org", i), "instagram"); err != nil {
			return err
		}
	}
	return tx.Commit()
}
