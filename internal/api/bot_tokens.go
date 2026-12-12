package api

import (
 "errors"
 "net/http"
 "github.com/RinSync/server/internal/apps"
)

func(a *API) RegisterBotTokens(m *http.ServeMux,tokens apps.Tokens){
 m.HandleFunc("POST /api/v1/applications/tokens",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  var in struct{Application string `json:"application"`}
  if !decode(w,r,&in){return}
  token,err:=tokens.Issue(r.Context(),actor,in.Application)
  if errors.Is(err,apps.ErrDenied){fail(w,403,"forbidden");return}
  if err!=nil{fail(w,503,"unavailable");return}
  reply(w,201,map[string]any{"token":token,"expires_in":2592000})
 }))
 m.HandleFunc("POST /api/v1/applications/tokens/revoke",a.require(func(w http.ResponseWriter,r *http.Request,actor,session string){
  var in struct{Application string `json:"application"`}
  if !decode(w,r,&in){return}
  err:=tokens.RevokeAll(r.Context(),actor,in.Application)
  if errors.Is(err,apps.ErrDenied){fail(w,403,"forbidden");return}
  if err!=nil{fail(w,503,"unavailable");return}
  reply(w,204,nil)
 }))
}
