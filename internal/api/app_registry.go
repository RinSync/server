package api

import (
 "errors"
 "net/http"
 "regexp"
 "time"
 "github.com/RinSync/server/internal/apps"
)
var appIDPattern=regexp.MustCompile("^[a-f0-9]{32}$")

func(a *API) RegisterApplicationRegistry(m *http.ServeMux,registry apps.Registry){
 m.HandleFunc("POST /api/v1/applications",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  var in struct{Name string `json:"name"`;Scopes []string `json:"scopes"`}
  if !decode(w,r,&in){return}
  id,err:=registry.Register(r.Context(),actor,in.Name,in.Scopes)
  if errors.Is(err,apps.ErrInvalid){fail(w,400,"invalid_application");return}
  if err!=nil{fail(w,503,"unavailable");return}
  reply(w,201,map[string]string{"id":id,"manifest_url":id+"/manifest"})
 }))
 m.HandleFunc("GET /apps/{id}/manifest",func(w http.ResponseWriter,r *http.Request){
  id:=r.PathValue("id")
  if !appIDPattern.MatchString(id){fail(w,404,"not_found");return}
  manifest,err:=registry.Manifest(r.Context(),registry.Origin+"/apps/"+id,time.Now())
  if errors.Is(err,apps.ErrDenied){fail(w,404,"not_found");return}
  if err!=nil{fail(w,503,"unavailable");return}
  reply(w,200,manifest)
 })
}
