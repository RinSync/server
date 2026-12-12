package main

import (
 "context"
 "crypto/ed25519"
 "database/sql"
 "encoding/json"
 "log"
 "net"
 "net/http"
 "net/url"
 "os"
 "os/signal"
 "syscall"
 "strings"
 "time"

 "github.com/RinSync/server/internal/federation"
 "github.com/RinSync/server/internal/api"
 "github.com/RinSync/server/internal/apps"
 "github.com/RinSync/server/internal/auth"
 "github.com/RinSync/server/internal/community"
 "github.com/RinSync/server/internal/media"
 _ "github.com/lib/pq"
)

func main() {
 runCtx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
 defer stop()
 var workerDone,mediaDone chan struct{}
 keyIDs:=[]string{}
 seedPath,keyID:=os.Getenv("RINSYNC_SIGNING_SEED_FILE"),os.Getenv("RINSYNC_SIGNING_KEY_ID")
 if (seedPath=="")!=(keyID==""){log.Fatal("both signing seed and key ID required")}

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
 enabled := peersPath != "" || seedPath != ""
 if enabled && (dsn=="" || peersPath=="" || cert=="" || key==""){log.Fatal("federation requires database, peer configuration and TLS certificate/key")}
 if dsn!="" {
  if cert==""||key==""{log.Fatal("client API requires TLS")}
  db,err:=sql.Open("postgres",dsn)
  if err!=nil{log.Fatal("invalid database configuration")}
  defer db.Close()
  db.SetMaxOpenConns(20)
  db.SetMaxIdleConns(5)
  ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second)
  err=db.PingContext(ctx)
  if err==nil {
   var ready bool
   err=db.QueryRowContext(ctx,"SELECT to_regclass('federation_inbox') IS NOT NULL AND to_regclass('federation_nonces') IS NOT NULL AND to_regclass('federation_outbox') IS NOT NULL AND to_regclass('user_credentials') IS NOT NULL AND to_regclass('user_sessions') IS NOT NULL AND to_regclass('messages') IS NOT NULL AND to_regclass('media_uploads') IS NOT NULL AND to_regclass('media_gc') IS NOT NULL AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='media_gc' AND column_name='storage_backend') AND (SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='media_uploads' AND column_name IN ('size_bytes','storage_backend','storage_key'))=3 AND to_regclass('community_invites') IS NOT NULL AND to_regclass('applications') IS NOT NULL AND to_regclass('application_scopes') IS NOT NULL AND to_regclass('application_tokens') IS NOT NULL AND to_regclass('bot_events') IS NOT NULL AND to_regclass('bot_actions') IS NOT NULL AND to_regclass('bot_message_mutations') IS NOT NULL AND (SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='messages' AND column_name IN ('edited_at','deleted_at'))=2 AND to_regclass('remote_installation_revocations') IS NOT NULL AND to_regclass('application_commands') IS NOT NULL AND to_regclass('installation_commands') IS NOT NULL AND to_regclass('command_interactions') IS NOT NULL AND to_regclass('interaction_responses') IS NOT NULL AND to_regclass('interaction_response_requests') IS NOT NULL AND to_regclass('interaction_followups') IS NOT NULL AND to_regclass('interaction_modals') IS NOT NULL AND (SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name IN ('interaction_responses','interaction_followups') AND column_name='components')=2 AND (SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='command_interactions' AND column_name IN ('source_response_id','source_followup_id'))=2 AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='application_commands' AND column_name='options') AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='installation_commands' AND column_name='options') AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='command_interactions' AND column_name='arguments') AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='federation_outbox' AND column_name='cancelled_at') AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='federation_outbox' AND column_name='failed_at') AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='federation_outbox' AND column_name='stream_key') AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='federation_outbox' AND column_name='stream_sequence') AND (SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name IN ('messages','interaction_responses','interaction_followups') AND column_name='embeds')=3 AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='messages' AND column_name='components') AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='command_interactions' AND column_name='source_message_id')").Scan(&ready)
   if !ready && err==nil {cancel();log.Fatal("apply federation migrations before starting")}
  }
  cancel()
  if err!=nil{log.Fatal("database unavailable")}
  clientAPI:=api.New(auth.Accounts{DB:db,Origin:origin},auth.Sessions{DB:db},community.Store{DB:db,Origin:origin},os.Getenv("RINSYNC_ALLOW_REGISTRATION")=="true")
  configCtx,configCancel:=context.WithTimeout(runCtx,5*time.Second)
  mediaStore,err:=media.Configure(configCtx,db,origin,os.Getenv)
  configCancel()
  if err!=nil{log.Fatal(err)}
  clientAPI.MediaFiles=mediaStore.Files
  clientAPI.MediaObjects=mediaStore.Objects
  clientAPI.MediaWriteBackend=mediaStore.WriteBackend
  mediaDone=make(chan struct{})
  go func(){defer close(mediaDone);mediaStore.RunGC(runCtx,func(error){log.Print("media cleanup failed")})}()
  clientAPI.Register(mux)
  if enabled {
  file,err:=os.Open(peersPath)
  if err!=nil{log.Fatal("cannot open peer configuration")}
  peers,err:=federation.LoadPeers(file)
  file.Close()
  if err!=nil{log.Fatal("invalid peer configuration")}
  var signingKey ed25519.PrivateKey
  if seedPath!="" {
   signingKey,err=federation.LoadSigningKey(seedPath)
   if err!=nil{log.Fatal("invalid application signing key")}
   clientAPI.RegisterApplicationRegistry(mux,apps.Registry{DB:db,Origin:origin,KeyID:keyID,Key:signingKey})
   clientAPI.RegisterBotTokens(mux,apps.Tokens{DB:db})
   clientAPI.RegisterBotEvents(mux,apps.Tokens{DB:db},apps.EventQueue{DB:db},origin,peers.AllowsOrigin)
   sender,err:=federation.LoadSender(origin,keyID,seedPath,peers)
   if err!=nil{log.Fatal("invalid outbound signing configuration")}
   keyIDs=append(keyIDs,keyID)
   workerDone=make(chan struct{})
   go func(){defer close(workerDone);federation.Outbox{DB:db,Sender:sender}.Run(runCtx,func(error){log.Print("outbox worker failed")})}()
  }
  clientAPI.RegisterApplications(mux,apps.Installer{DB:db,Origin:origin,Resolve:func(o,k string)(ed25519.PublicKey,bool){
   if o==origin {if len(signingKey)==ed25519.PrivateKeySize && k==keyID{return signingKey.Public().(ed25519.PublicKey),true};return nil,false}
   peer,ok:=peers.Resolve(o,k);return peer.PublicKey,ok
  }})
  api.RegisterFederatedMedia(mux,mediaStore,federation.HTTPVerifier{Audience:origin,Resolve:peers.Resolve})
  mux.Handle(federation.InboxPath,federation.Receiver{Store:federation.Inbox{DB:db,Project:apps.ProjectEvent},Verifier:federation.HTTPVerifier{Audience:origin,Resolve:peers.Resolve},Audience:origin})
  }
 }
 mux.HandleFunc("GET /healthz", func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","application/json")
  json.NewEncoder(w).Encode(map[string]string{"status":"ok"})
 })
 mux.HandleFunc("GET /.well-known/rinsync",func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","application/json")
  json.NewEncoder(w).Encode(map[string]any{"version":"0.1","origin":origin,"key_ids":keyIDs,"federation_enabled":enabled})
 })
 srv:=&http.Server{Addr:addr,Handler:mux,ReadHeaderTimeout:5*time.Second,ReadTimeout:10*time.Second,WriteTimeout:10*time.Second,IdleTimeout:60*time.Second,MaxHeaderBytes:16384}
 go func(){<-runCtx.Done();ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel();if srv.Shutdown(ctx)!=nil{srv.Close()}}()
 if cert!=""||key!="" {
  if cert==""||key==""{log.Fatal("both TLS files required")}
  err=srv.ListenAndServeTLS(cert,key)
 } else {
 host,_,addrErr:=net.SplitHostPort(addr)
 if addrErr!=nil||net.ParseIP(host)==nil||!net.ParseIP(host).IsLoopback(){log.Fatal("cleartext development listener must use loopback IP")}
 err=srv.ListenAndServe()
 }
 stop()
 if workerDone!=nil{<-workerDone}
 if mediaDone!=nil{<-mediaDone}
 if err!=nil&&err!=http.ErrServerClosed{log.Fatal(err)}
}
