package api

import "net/http"

func(a *API) createInvite(w http.ResponseWriter,r *http.Request,actor,session string){
 var in struct{Community string `json:"community_id"`;Uses int `json:"uses"`;TTL int `json:"ttl_seconds"`}
 if !decode(w,r,&in){return}
 token,err:=a.Communities.CreateInvite(r.Context(),actor,in.Community,in.Uses,in.TTL)
 if !communityError(w,err){reply(w,201,map[string]string{"token":token})}
}
func(a *API) joinInvite(w http.ResponseWriter,r *http.Request,actor,session string){
 var in struct{Token string `json:"token"`}
 if !decode(w,r,&in){return}
 id,err:=a.Communities.JoinInvite(r.Context(),actor,in.Token)
 if !communityError(w,err){reply(w,200,map[string]string{"community_id":id})}
}
