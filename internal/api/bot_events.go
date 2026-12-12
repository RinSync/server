package api

import (
 "errors"
 "net/http"
 "net/url"
 "github.com/RinSync/server/internal/federation"
 "strconv"
 "strings"
 "github.com/RinSync/server/internal/apps"
)

func(a *API) RegisterBotEvents(m *http.ServeMux,tokens apps.Tokens,queue apps.EventQueue,origin string,allowed func(string)bool){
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
 m.HandleFunc("POST /api/v1/bot/interactions/respond",requireBot(func(w http.ResponseWriter,r *http.Request,app string){
  var in struct{Interaction string `json:"interaction_id"`; RequestID string `json:"request_id"`; Kind string `json:"kind"`; Ephemeral bool `json:"ephemeral"`; Body string `json:"body"`; Embeds []apps.Embed `json:"embeds"`; Modal *apps.Modal `json:"modal"`; Components []apps.ActionRow `json:"components"`}
  if !decode(w,r,&in){return}
  u,err:=url.Parse(in.Interaction)
  if err!=nil||u.Scheme!="https"||u.Host==""||u.User!=nil{fail(w,400,"invalid_interaction");return}
  audience:="https://"+u.Host
  if audience!=origin&&(allowed==nil||!allowed(audience)){fail(w,403,"untrusted_destination");return}
  result,queued,err:=apps.SubmitResponse(r.Context(),queue.DB,origin,audience,app,apps.ResponseAction{Interaction:in.Interaction,RequestID:in.RequestID,Kind:in.Kind,Ephemeral:in.Ephemeral,Body:in.Body,Embeds:in.Embeds,Modal:in.Modal,Components:in.Components})
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_response")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case errors.Is(err,apps.ErrConflict)||errors.Is(err,federation.ErrEventConflict):fail(w,409,"response_conflict")
  case err!=nil:fail(w,503,"unavailable")
  case queued:reply(w,202,map[string]string{"status":"queued","event_id":result})
  default:reply(w,200,map[string]string{"status":"accepted","event_id":result})
  }
 }))
 m.HandleFunc("PUT /api/v1/bot/commands",requireBot(func(w http.ResponseWriter,r *http.Request,app string){
  var in struct{Commands []apps.Command `json:"commands"`}
  if !decode(w,r,&in){return}
  err:=(apps.Registry{DB:queue.DB,Origin:origin}).ReplaceCommands(r.Context(),app,in.Commands)
  switch {
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_commands")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,204,nil)
  }
 }))
 m.HandleFunc("POST /api/v1/bot/messages/mutate",requireBot(func(w http.ResponseWriter,r *http.Request,app string){
  var in struct{Message string `json:"message_id"`;Installation string `json:"installation_id"`;Epoch uint64 `json:"epoch"`;RequestID string `json:"request_id"`;Kind string `json:"kind"`;Body string `json:"body"`;Embeds []apps.Embed `json:"embeds"`;Components []apps.ActionRow `json:"components"`}
  if !decode(w,r,&in){return}
  u,err:=url.Parse(in.Message)
  if err!=nil||u.Scheme!="https"||u.Host==""||u.User!=nil{fail(w,400,"invalid_message");return}
  audience:="https://"+u.Host
  if audience!=origin&&(allowed==nil||!allowed(audience)){fail(w,403,"untrusted_destination");return}
  id,channel,queued,err:=apps.SubmitMutation(r.Context(),queue.DB,origin,audience,app,apps.MessageMutation{Message:in.Message,Installation:in.Installation,Epoch:in.Epoch,RequestID:in.RequestID,Kind:in.Kind,Body:in.Body,Embeds:in.Embeds,Components:in.Components})
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_mutation")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case errors.Is(err,apps.ErrConflict)||errors.Is(err,federation.ErrEventConflict):fail(w,409,"request_conflict")
  case err!=nil:fail(w,503,"unavailable")
  case queued:reply(w,202,map[string]string{"status":"queued","event_id":id})
  default:a.Hub.Publish(channel);reply(w,200,map[string]string{"status":"accepted","event_id":id})
  }
 }))
 m.HandleFunc("POST /api/v1/bot/messages",requireBot(func(w http.ResponseWriter,r *http.Request,app string){
  var in struct{
   Installation string `json:"installation_id"`
   Community string `json:"community_id"`
   Channel string `json:"channel_id"`
   Epoch uint64 `json:"epoch"`
   RequestID string `json:"request_id"`
   Body string `json:"body"`
   Embeds []apps.Embed `json:"embeds"`
   Components []apps.ActionRow `json:"components"`
  }
  if !decode(w,r,&in){return}
  u,err:=url.Parse(in.Community)
  if err!=nil||u.Scheme!="https"||u.Host==""||u.User!=nil{fail(w,400,"invalid_community");return}
  audience:="https://"+u.Host
  if audience!=origin&&(allowed==nil||!allowed(audience)){fail(w,403,"untrusted_destination");return}
  action:=apps.SendAction{Installation:in.Installation,Community:in.Community,Channel:in.Channel,Epoch:in.Epoch,RequestID:in.RequestID,Body:in.Body,Embeds:in.Embeds,Components:in.Components}
  result,queued,err:=apps.SubmitSend(r.Context(),queue.DB,origin,audience,app,action)
  switch {
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_action")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case errors.Is(err,apps.ErrConflict)||errors.Is(err,federation.ErrEventConflict):fail(w,409,"request_conflict")
  case err!=nil:fail(w,503,"unavailable")
  case queued:reply(w,202,map[string]string{"status":"queued","event_id":result})
  default:a.Hub.Publish(in.Channel);reply(w,201,map[string]string{"status":"created","message_id":result})
  }
 }))
 m.HandleFunc("GET /api/v1/bot/actions",requireBot(func(w http.ResponseWriter,r *http.Request,app string){
  q:=r.URL.Query()
  status,err:=apps.RemoteStatus(r.Context(),queue.DB,origin,app,q.Get("audience"),q.Get("event_id"))
  switch {
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_action")
  case errors.Is(err,apps.ErrDenied):fail(w,404,"not_found")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,200,status)
  }
 }))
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
