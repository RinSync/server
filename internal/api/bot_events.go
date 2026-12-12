package api

import (
 "errors"
 "net/http"
 "strconv"
 "strings"
 "github.com/RinSync/server/internal/apps"
)

func(a *API) RegisterBotEvents(m *http.ServeMux,tokens apps.Tokens,queue apps.EventQueue){
 requireBot:=func(next func(http.ResponseWriter,*http.Request,string))http.HandlerFunc{
  return func(w http.ResponseWriter,r *http.Request){
   headers:=r.Header.Values("Authorization")
   if len(headers)!=1||!strings.HasPrefix(headers[0],"Bearer "){fail(w,401,"unauthorized");return}
   app,err:=tokens.Authenticate(r.Context(),strings.TrimPrefix(headers[0],"Bearer "))
   if errors.Is(err,apps.ErrDenied){fail(w,401,"unauthorized");return}
   if err!=nil{fail(w,503,"unavailable");return}
   next(w,r,app)
  }
 }
 m.HandleFunc("GET /api/v1/bot/events",requireBot(func(w http.ResponseWriter,r *http.Request,app string){
  limit:=20
  if raw:=r.URL.Query().Get("limit");raw!=""{n,err:=strconv.Atoi(raw);if err!=nil||n<1||n>50{fail(w,400,"invalid_limit");return};limit=n}
  events,err:=queue.Pending(r.Context(),app,limit)
  if err!=nil{fail(w,503,"unavailable");return}
  reply(w,200,events)
 }))
 m.HandleFunc("POST /api/v1/bot/events/ack",requireBot(func(w http.ResponseWriter,r *http.Request,app string){
  var in struct{Origin string `json:"origin"`;ID string `json:"id"`}
  if !decode(w,r,&in){return}
  err:=queue.Acknowledge(r.Context(),app,in.Origin,in.ID)
  if errors.Is(err,apps.ErrInvalid){fail(w,400,"invalid_event");return}
  if errors.Is(err,apps.ErrDenied){fail(w,404,"not_found");return}
  if err!=nil{fail(w,503,"unavailable");return}
  reply(w,204,nil)
 }))
}
