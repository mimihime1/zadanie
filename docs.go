package main

import (
	"embed"
	"net/http"
)

//go:embed swagger
var assets embed.FS

func routes(a api) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /swagger/", http.FileServerFS(assets))
	mux.Handle("/", a)
	return mux
}
