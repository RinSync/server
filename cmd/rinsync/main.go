package main

import (
 "encoding/json"
 "log"
 "net"
 "net/http"
 "net/url"
 "os"
 "strings"
 "time"
)

func main() {
 origin := os.Getenv("RINSYNC_ORIGIN")
 u, err := url.Parse(origin)
 if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(u.Host, "%") {
  log.Fatal("RINSYNC_ORIGIN must be an HTTPS origin without a path")
 }
 addr := os.Getenv("RINSYNC_LISTEN")
 if addr == "" { addr = "127.0.0.1:8080" }
 mux := http.NewServeMux()
 mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
  w.Header().Set("Content-Type", "application/json")
  json.NewEncoder(w).Encode(map[string]string{"status":"ok"})
 })
 mux.HandleFunc("GET /.well-known/rinsync", func(w http.ResponseWriter, r *http.Request) {
  w.Header().Set("Content-Type", "application/json")
  json.NewEncoder(w).Encode(map[string]any{"version":"0.1", "origin":origin, "key_ids":[]string{}, "federation_enabled":false})
 })
 listener, err := net.Listen("tcp", addr)
 if err != nil { log.Fatal(err) }
 srv := &http.Server{Handler:mux, ReadHeaderTimeout:5*time.Second, ReadTimeout:10*time.Second, WriteTimeout:10*time.Second, IdleTimeout:60*time.Second, MaxHeaderBytes:16384}
 log.Fatal(srv.Serve(listener))
}
