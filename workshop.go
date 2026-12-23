package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type line struct{ Product, Quantity int }

func list(tx *sql.Tx, q string, args ...any) json.RawMessage {
	var b []byte
	check(tx.QueryRow("select coalesce(json_agg(x),'[]') from ("+q+") x", args...).Scan(&b))
	return b
}
func workshop(tx *sql.Tx, r *http.Request, u session) any {
	path := r.Method + " " + r.URL.Path
	switch path {
	case "GET /staff":
		return list(tx, "select id,email,owner from staff order by id")
	case "GET /clients":
		return list(tx, "select * from clients order by id desc")
	case "POST /clients":
		x := read[struct{ Name, Phone string }](r)
		return insert(tx, "insert into clients(name,phone) values($1,$2)", strings.TrimSpace(x.Name), strings.TrimSpace(x.Phone))
	case "GET /products":
		return list(tx, "select * from inventory order by id")
	case "POST /products":
		x := read[struct {
			Name, SKU string
			Price     int64
		}](r)
		return insert(tx, "insert into products(name,sku,price) values($1,$2,$3)", x.Name, strings.TrimSpace(x.SKU), x.Price)
	case "POST /receipts":
		x := read[struct {
			Product, Quantity int
			Cost              *int64
		}](r)
		require(x.Quantity > 0 && x.Cost != nil, 400, "quantity and unit cost required")
		return insert(tx, "insert into movements(product,quantity,price,employee) values($1,$2,$3,$4)", x.Product, x.Quantity, *x.Cost, u.id)
	case "GET /movements":
		return list(tx, "select m.*,coalesce(t.status='cancelled',false) as reversed from movements m left join tickets t on t.id=m.ticket order by m.id desc")
	case "GET /orders":
		return list(tx, "select * from totals where status<>'sold' order by id desc")
	case "POST /orders":
		x := read[struct {
			Client          int
			Device, Problem string
			Assignee        *int
		}](r)
		return insert(tx, "insert into tickets(employee,client,device,problem,assignee) values($1,$2,$3,$4,$5)", u.id, x.Client, x.Device, x.Problem, x.Assignee)
	case "GET /sales":
		return list(tx, "select * from totals where status='sold' order by id desc")
	case "POST /sales":
		x := read[struct {
			Client *int
			Items  []line
		}](r)
		id := insert(tx, "insert into tickets(employee,client,status,closed) values($1,$2,'sold',now())", u.id, x.Client)
		consume(tx, id, u.id, x.Items)
		return id
	case "GET /reports":
		require(u.owner, 403, "owner only")
		from, e := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
		to, e2 := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
		require(e == nil && e2 == nil && from.Before(to), 400, "expected from < to in RFC3339")
		return result{"revenue": list(tx, "select status,count(*) as count,sum(total) as amount from totals where closed >= $1 and closed < $2 and status in ('issued','sold') group by status", from, to),
			"orders_now":    list(tx, "select status,count(*) from tickets where status<>'sold' group by status"),
			"inventory_now": list(tx, "select * from inventory order by stock,id")}
	}
	p := strings.Split(r.URL.Path, "/")
	require((len(p) == 3 || len(p) == 4) && (p[1] == "orders" || p[1] == "sales"), 404, "not found")
	id, e := strconv.Atoi(p[2])
	require(e == nil, 400, "invalid id")
	var status string
	check(tx.QueryRow("select status from tickets where id=$1 for update", id).Scan(&status))
	require((p[1] == "sales") == (status == "sold"), 404, "not found")
	if len(p) == 3 && r.Method == "GET" {
		return result{"ticket": list(tx, "select * from totals where id=$1", id), "jobs": list(tx, "select * from jobs where ticket=$1", id), "items": list(tx, "select product,-quantity as quantity,price from movements where ticket=$1", id)}
	}
	require(len(p) == 4 && r.Method == "POST", 404, "not found")
	editable := status == "new" || status == "repair"
	require(editable || status == "ready", 409, "closed")
	switch p[3] {
	case "status":
		x := read[struct{ Status string }](r)
		next := map[string]string{"new": "repair", "repair": "ready", "ready": "issued"}
		require(x.Status == next[status] || x.Status == "cancelled" || (status == "ready" && x.Status == "repair"), 409, "invalid transition")
		_, e = tx.Exec("update tickets set status=$1,closed=case when $1 in ('issued','cancelled') then now() end where id=$2", x.Status, id)
		check(e)
	case "assign":
		x := read[struct{ Assignee int }](r)
		_, e = tx.Exec("update tickets set assignee=$1 where id=$2", x.Assignee, id)
		check(e)
	case "jobs":
		require(editable, 409, "ready")
		x := read[struct {
			Name  string
			Price int64
		}](r)
		return insert(tx, "insert into jobs(ticket,name,price) values($1,$2,$3)", id, x.Name, x.Price)
	case "parts":
		require(editable, 409, "ready")
		consume(tx, id, u.id, read[struct{ Items []line }](r).Items)
	default:
		panic(failure{404, "not found"})
	}
	return result{"ok": true}
}
func consume(tx *sql.Tx, ticket, employee int, items []line) {
	require(len(items) > 0, 400, "empty items")
	// Lock products in a consistent order, then read stock in a fresh statement.
	sort.Slice(items, func(i, j int) bool { return items[i].Product < items[j].Product })
	for _, x := range items {
		require(x.Quantity > 0 && x.Quantity <= 100000, 400, "invalid quantity")
		var price, stock int64
		check(tx.QueryRow("select price from products where id=$1 for update", x.Product).Scan(&price))
		check(tx.QueryRow("select stock from inventory where id=$1", x.Product).Scan(&stock))
		require(stock >= int64(x.Quantity), 409, "insufficient stock")
		_, e := tx.Exec("insert into movements(product,employee,ticket,quantity,price) values($1,$2,$3,$4,$5)", x.Product, employee, ticket, -x.Quantity, price)
		check(e)
	}
}
