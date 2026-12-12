package api

import (
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strconv"
 "encoding/base64"
 "encoding/hex"

 "github.com/RinSync/server/internal/federation"
 "github.com/RinSync/server/internal/media"
)

func RegisterFederatedMedia(m *http.ServeMux,store media.Store,verifier federation.HTTPVerifier){
 slots:=make(chan struct{},4)
 m.HandleFunc("POST "+federation.MediaFetchPath,func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Cache-Control","no-store")
  select{case slots<-struct{}{}:defer func(){<-slots}();default:fail(w,429,"media_busy");return}
  if r.Header.Get("Content-Type")!="application/json"{fail(w,415,"json_required");return}
  raw,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,16384))
  if err!=nil{fail(w,400,"invalid_body");return}
  accepted,err:=verifier.VerifyMediaRequest(r,raw)
  if err!=nil{fail(w,401,"unauthorized");return}
  var q media.FetchRequest
  d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
  if d.Decode(&q)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_request");return}
  claimed,err:=store.ClaimNonce(r.Context(),accepted.Origin,accepted.Nonce,accepted.ExpiresAt)
  if err!=nil{fail(w,503,"unavailable");return}
  if !claimed{fail(w,409,"replayed_request");return}
  attachment,data,err:=store.FetchBot(r.Context(),accepted.Origin,q)
  switch{
  case errors.Is(err,media.ErrInvalid):fail(w,400,"invalid_request");return
  case errors.Is(err,media.ErrDenied):fail(w,403,"forbidden");return
  case err!=nil:fail(w,503,"unavailable");return
  }
  digest,err:=hex.DecodeString(attachment.SHA256)
  if err!=nil{fail(w,503,"unavailable");return}
  w.Header().Set("Content-Digest","sha-256=:"+base64.StdEncoding.EncodeToString(digest)+":")
  w.Header().Set("Content-Type","application/octet-stream")
  w.Header().Set("X-Content-Type-Options","nosniff")
  w.Header().Set("Content-Length",strconv.Itoa(len(data)))
  w.WriteHeader(200)
  _,_=w.Write(data)
 })
}
