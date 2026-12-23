package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
	"io"
	"log"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"
)

type api struct{ db *sql.DB }
type session struct {
	id    int
	owner bool
}
type credentials struct{ Email, Password string }
type result = map[string]any
type failure struct {
	code    int
	message string
}

func require(ok bool, code int, msg string) {
	if !ok {
		panic(failure{code, msg})
	}
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func read[T any](r *http.Request) T {
	var x T
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	require(d.Decode(&x) == nil && d.Decode(new(any)) == io.EOF, 400, "invalid JSON")
	return x
}
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func (a api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	defer func() {
		if v := recover(); v != nil {
			f, ok := v.(failure)
			if !ok {
				f = failure{500, "internal error"}
				if e, yes := v.(error); yes {
					var p *pq.Error
					switch {
					case errors.Is(e, sql.ErrNoRows):
						f = failure{404, "not found"}
					case errors.As(e, &p) && strings.HasPrefix(string(p.Code), "23"):
						f = failure{409, "duplicate or invalid reference/value"}
					default:
						log.Print(e)
					}
				} else {
					log.Print(v)
				}
			}
			w.WriteHeader(f.code)
			json.NewEncoder(w).Encode(result{"error": f.message})
		}
	}()
	r.Body = http.MaxBytesReader(w, r.Body, 65536)
	tx, e := a.db.BeginTx(r.Context(), nil)
	check(e)
	defer tx.Rollback()
	out := dispatch(tx, r)
	check(tx.Commit())
	json.NewEncoder(w).Encode(out)
}
func dispatch(tx *sql.Tx, r *http.Request) any {
	path := r.Method + " " + r.URL.Path
	var u session
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if path != "POST /register" && path != "POST /login" {
		require(ok && token != "", 401, "login required")
		e := tx.QueryRow("select id,owner from staff join sessions on employee=id where digest=$1 and expires>now()", digest(token)).Scan(&u.id, &u.owner)
		require(e != sql.ErrNoRows, 401, "invalid session")
		check(e)
	}
	switch path {
	case "POST /register", "POST /staff", "POST /login":
		c := read[credentials](r)
		email := strings.ToLower(strings.TrimSpace(c.Email))
		m, e := mail.ParseAddress(email)
		require(e == nil && m.Address == email && len(c.Password) >= 10 && len(c.Password) <= 72, 400, "email and password (10-72 bytes) required")
		if path == "POST /login" {
			var hash string
			e = tx.QueryRow("select id,hash,owner from staff where email=$1", email).Scan(&u.id, &hash, &u.owner)
			if e != sql.ErrNoRows {
				check(e)
			}
			require(e == nil && bcrypt.CompareHashAndPassword([]byte(hash), []byte(c.Password)) == nil, 401, "invalid credentials")
			token = rand.Text()
			_, e = tx.Exec("delete from sessions where expires<=now()")
			check(e)
			_, e = tx.Exec("insert into sessions(digest,employee) values($1,$2)", digest(token), u.id)
			check(e)
			return result{"token": token, "id": u.id, "owner": u.owner}
		}
		owner := path == "POST /register"
		require(owner || u.owner, 403, "owner only")
		hash, e := bcrypt.GenerateFromPassword([]byte(c.Password), 12)
		check(e)
		return insert(tx, "insert into staff(email,hash,owner) values($1,$2,$3)", email, string(hash), owner)
	case "POST /logout":
		_, e := tx.Exec("delete from sessions where digest=$1", digest(token))
		check(e)
		return result{"ok": true}
	}
	return workshop(tx, r, u)
}
func insert(tx *sql.Tx, q string, args ...any) int {
	var id int
	check(tx.QueryRow(q+" returning id", args...).Scan(&id))
	return id
}
func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("set DATABASE_URL")
	}
	db, e := sql.Open("postgres", dsn)
	check(e)
	defer db.Close()
	db.SetMaxOpenConns(12)
	check(db.Ping())
	s := http.Server{Addr: "127.0.0.1:8080", Handler: routes(api{db}), ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Println(s.Addr)
	log.Fatal(s.ListenAndServe())
}
