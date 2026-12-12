package api

import (
 "errors"
 "encoding/json"
 "net/http"

 "github.com/RinSync/server/internal/apps"
)

// RegisterApplications enables installation only when a trusted key resolver
// has been configured by the operator.
func(a *API) RegisterApplications(m *http.ServeMux,installer apps.Installer){
 if installer.DB==nil||installer.Resolve==nil{return}
 m.HandleFunc("GET /api/v1/interactions/modal",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  w.Header().Set("Cache-Control","no-store")
  modal,err:=installer.ReadModal(r.Context(),actor,r.URL.Query().Get("interaction_id"))
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_interaction")
  case errors.Is(err,apps.ErrDenied):fail(w,404,"not_found")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,200,modal)
  }
 }))
 m.HandleFunc("POST /api/v1/interactions/modal",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  w.Header().Set("Cache-Control","no-store")
  var in struct{Interaction string `json:"interaction_id"`;Values map[string]string `json:"values"`}
  if !decode(w,r,&in){return}
  id,err:=installer.SubmitModal(r.Context(),actor,in.Interaction,in.Values)
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_modal")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case errors.Is(err,apps.ErrConflict):fail(w,409,"already_submitted")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,202,map[string]string{"interaction_id":id,"status":"queued"})
  }
 }))
 m.HandleFunc("GET /api/v1/interactions/followups",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  w.Header().Set("Cache-Control","no-store")
  result,err:=installer.ReadFollowups(r.Context(),actor,r.URL.Query().Get("interaction_id"))
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_interaction")
  case errors.Is(err,apps.ErrDenied):fail(w,404,"not_found")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,200,result)
  }
 }))
 m.HandleFunc("GET /api/v1/interactions/response",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  response,err:=installer.ReadResponse(r.Context(),actor,r.URL.Query().Get("interaction_id"))
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_interaction")
  case errors.Is(err,apps.ErrDenied):fail(w,404,"not_found")
  case err!=nil:fail(w,503,"unavailable")
  default:w.Header().Set("Cache-Control","no-store");reply(w,200,response)
  }
 }))
 m.HandleFunc("GET /api/v1/commands",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  commands,err:=installer.AvailableCommands(r.Context(),actor,r.URL.Query().Get("community_id"))
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_community")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,200,commands)
  }
 }))
 m.HandleFunc("POST /api/v1/interactions/response-components",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  w.Header().Set("Cache-Control","no-store")
  var in struct{Source string `json:"source_id"`;CustomID string `json:"custom_id"`;Values []string `json:"values"`}
  if !decode(w,r,&in){return}
  id,err:=installer.InvokeResponseComponent(r.Context(),actor,in.Source,in.CustomID,in.Values)
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_component")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,202,map[string]string{"interaction_id":id,"status":"queued"})
  }
 }))
 m.HandleFunc("POST /api/v1/interactions/components",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  var in struct{Message string `json:"message_id"`;CustomID string `json:"custom_id"`;Values []string `json:"values"`}
  if !decode(w,r,&in){return}
  id,err:=installer.InvokeComponent(r.Context(),actor,in.Message,in.CustomID,in.Values)
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_component")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,202,map[string]string{"interaction_id":id,"status":"queued"})
  }
 }))
 m.HandleFunc("POST /api/v1/interactions",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  var in struct{Community string `json:"community_id"`;Channel string `json:"channel_id"`;Installation string `json:"installation_id"`;Name string `json:"name"`;Arguments map[string]json.RawMessage `json:"arguments"`}
  if !decode(w,r,&in){return}
  id,err:=installer.Invoke(r.Context(),actor,in.Community,in.Channel,in.Installation,in.Name,in.Arguments)
  switch{
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_interaction")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,202,map[string]string{"interaction_id":id,"status":"queued"})
  }
 }))
 m.HandleFunc("POST /api/v1/applications/revoke",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
 var in struct{Community string `json:"community_id"`; Installation string `json:"installation_id"`}
 if !decode(w,r,&in){return}
 err:=installer.Revoke(r.Context(),actor,in.Community,in.Installation)
 switch {
 case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_input")
 case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
 case err!=nil:fail(w,503,"unavailable")
 default:reply(w,204,nil)
 }
 }))
 m.HandleFunc("POST /api/v1/applications/install",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  var in struct{
   Community string `json:"community_id"`
   Manifest apps.SignedManifest `json:"manifest"`
   Scopes []string `json:"scopes"`
  }
  if !decode(w,r,&in){return}
  result,err:=installer.Install(r.Context(),actor,in.Community,in.Manifest,in.Scopes)
  switch {
  case errors.Is(err,apps.ErrInvalid):fail(w,400,"invalid_manifest")
  case errors.Is(err,apps.ErrDenied):fail(w,403,"forbidden")
  case errors.Is(err,apps.ErrConflict):fail(w,409,"installation_conflict")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,201,map[string]any{"id":result.ID,"community_id":result.Community,"application":result.Application,"scopes":result.Scopes,"epoch":result.Epoch})
  }
 }))
}
