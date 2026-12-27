package main

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"net/http"
	"time"
)

func serve() http.Handler {
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /api/maneuvers/health", func(w http.ResponseWriter, r *http.Request) {
		write(w, 200, map[string]string{"status": "ok", "service": "route-maneuvers"})
	})
	slots := make(chan struct{}, 2)
	mux.HandleFunc("POST /api/maneuvers", func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			write(w, 503, map[string]string{"detail": "服务繁忙"})
			return
		}
		var fc route
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
		err := d.Decode(&fc)
		if err == nil {
			if tail := d.Decode(new(any)); tail != io.EOF {
				err = tail
				if err == nil {
					err = errors.New("extra object")
				}
			}
		}
		if err != nil {
			code := 400
			var size *http.MaxBytesError
			if errors.As(err, &size) {
				code = 413
			}
			write(w, code, map[string]string{"detail": "请求体必须是单份路线 GeoJSON，最大 8 MiB"})
			return
		}
		algorithm := r.URL.Query().Get("algorithm")
		if algorithm == "" {
			algorithm = "baseline"
			for _, f := range fc.Features {
				if f.Properties.Nav != nil {
					algorithm = "topology"
					break
				}
			}
		}
		var list any
		switch algorithm {
		case "baseline":
			list, err = build(fc)
		case "topology":
			list, err = topology(fc)
		default:
			write(w, 400, map[string]string{"detail": "algorithm 仅支持 topology 或 baseline"})
			return
		}
		if err != nil {
			write(w, 422, map[string]string{"detail": err.Error()})
			return
		}
		write(w, 200, map[string]any{"locale": "zh-CN", "algorithm": algorithm, "maneuvers": list})
	})
	return mux
}
func main() {
	addr := flag.String("listen", "127.0.0.1:8402", "HTTP address")
	flag.Parse()
	server := &http.Server{Addr: *addr, Handler: serve(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("route-maneuvers listening on %s", *addr)
	log.Fatal(server.ListenAndServe())
}
