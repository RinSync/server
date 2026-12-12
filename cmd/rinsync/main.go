package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "log"
 "net"
 "net/http"
 "net/url"
 "os"
 "strings"
 "time"

 "github.com/RinSync/server/internal/federation"
 _ "github.com/lib/pq"
)

func main() {
 origin := os.Getenv("RINSYNC_ORIGIN")
 u, err := url.Parse(origin)
 if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(origin, "%?#") {
  log.Fatal("RINSYNC_ORIGIN must be an HTTPS origin without a path")
 }
 addr := os.Getenv("RINSYNC_LISTEN")
 if addr == "" { addr = "127.0.0.1:8080" }
 mux := http.NewServeMux()
 dsn, peersPath := os.Getenv("RINSYNC_DATABASE_URL"), os.Getenv("RINSYNC_PEERS_FILE")
 cert, key := os.Getenv("RINSYNC_TLS_CERT"), os.Getenv("RINSYNC_TLS_KEY")
 enabled := dsn != "" || peersPath != ""
 if enabled {
  if dsn=="" || peersPath=="" || cert=="" || key=="" {log.Fatal("federation requires database, peer configuration and TLS certificate/key")}
  file,err:=os.Open(peersPath)
  if err!=nil{log.Fatal("cannot open peer configuration")}
  peers,err:=federation.LoadPeers(file)
  file.Close()
  if err!=nil{log.Fatal("invalid peer configuration")}
  db,err:=sql.Open("postgres",dsn)
  if err!=nil{log.Fatal("invalid database configuration")}
  defer db.Close()
  db.SetMaxOpenConns(20)
  db.SetMaxIdleConns(5)
  ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second)
  err=db.PingContext(ctx)
  if err==nil {
   var ready bool
   err=db.QueryRowContext(ctx,"SELECT to_regclass('federation_inbox') IS NOT NULL AND to_regclass('federation_nonces') IS NOT NULL").Scan(&ready)
   if !ready && err==nil {cancel();log.Fatal("apply federation migrations before starting")}
  }
  cancel()
  if err!=nil{log.Fatal("database unavailable")}
  mux.Handle(federation.InboxPath,federation.Receiver{Store:federation.Inbox{DB:db},Verifier:federation.HTTPVerifier{Audience:origin,Resolve:peers.Resolve},Audience:origin})
 }
 mux.HandleFunc("GET /healthz", func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","application/json")
  json.NewEncoder(w).Encode(map[string]string{"status":"ok"})
 })
 mux.HandleFunc("GET /.well-known/rinsync",func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","application/json")
  json.NewEncoder(w).Encode(map[string]any{"version":"0.1","origin":origin,"key_ids":[]string{},"federation_enabled":enabled})
 })
 srv:=&http.Server{Addr:addr,Handler:mux,ReadHeaderTimeout:5*time.Second,ReadTimeout:10*time.Second,WriteTimeout:10*time.Second,IdleTimeout:60*time.Second,MaxHeaderBytes:16384}
 if cert!=""||key!="" {
  if cert==""||key==""{log.Fatal("both TLS files required")}
  log.Fatal(srv.ListenAndServeTLS(cert,key))
 }
 host,_,err:=net.SplitHostPort(addr)
 if err!=nil||net.ParseIP(host)==nil||!net.ParseIP(host).IsLoopback(){log.Fatal("cleartext development listener must use loopback IP")}
 log.Fatal(srv.ListenAndServe())
}
