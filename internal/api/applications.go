package api

import (
 "errors"
 "net/http"

 "github.com/RinSync/server/internal/apps"
)

// RegisterApplications enables installation only when a trusted key resolver
// has been configured by the operator.
func(a *API) RegisterApplications(m *http.ServeMux,installer apps.Installer){
 if installer.DB==nil||installer.Resolve==nil{return}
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
