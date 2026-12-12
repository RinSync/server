package api

import (
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strings"
 "time"

 "github.com/RinSync/server/internal/auth"
 "github.com/RinSync/server/internal/community"
 "github.com/RinSync/server/internal/media"
)

type API struct {
 Accounts auth.Accounts
 Sessions auth.Sessions
 Communities community.Store
 AllowRegistration bool
 authSlots chan struct{}
 Hub *Hub
 MediaFiles *media.Filesystem
 MediaObjects *media.S3
 MediaWriteBackend string
}

func New(accounts auth.Accounts,sessions auth.Sessions,communities community.Store,allowRegistration bool)*API{
 return &API{Accounts:accounts,Sessions:sessions,Communities:communities,AllowRegistration:allowRegistration,authSlots:make(chan struct{},2),Hub:NewHub()}
}

func(a *API) Register(m *http.ServeMux){
 a.registerMedia(m)
 m.HandleFunc("POST /api/v1/register",a.register)
 m.HandleFunc("POST /api/v1/login",a.login)
 m.HandleFunc("POST /api/v1/logout",a.require(a.logout))
 m.HandleFunc("POST /api/v1/invites",a.require(a.createInvite))
 m.HandleFunc("POST /api/v1/invites/join",a.require(a.joinInvite))
 m.HandleFunc("GET /api/v1/communities",a.require(a.listCommunities))
 m.HandleFunc("POST /api/v1/communities",a.require(a.createCommunity))
 m.HandleFunc("GET /api/v1/channels",a.require(a.listChannels))
 m.HandleFunc("POST /api/v1/channels",a.require(a.createChannel))
 m.HandleFunc("GET /api/v1/messages",a.require(a.listMessages))
 m.HandleFunc("POST /api/v1/messages",a.require(a.sendMessage))
 m.HandleFunc("GET /api/v1/events",a.require(a.events))
}

func reply(w http.ResponseWriter,status int,v any){
 w.Header().Set("Content-Type","application/json")
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.WriteHeader(status)
 if status!=204{_ = json.NewEncoder(w).Encode(v)}
}
func fail(w http.ResponseWriter,status int,code string){reply(w,status,map[string]string{"error":code})}
func decode(w http.ResponseWriter,r *http.Request,v any)bool{
 if r.Header.Get("Content-Type")!="application/json"{fail(w,415,"json_required");return false}
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,131072));d.DisallowUnknownFields()
 if d.Decode(v)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return false}
 return true
}
func(a *API) slot(w http.ResponseWriter)bool{
 select{case a.authSlots<-struct{}{}:return true;default:w.Header().Set("Retry-After","1");fail(w,429,"auth_busy");return false}
}
func(a *API) register(w http.ResponseWriter,r *http.Request){
 if !a.AllowRegistration{fail(w,403,"registration_closed");return}
 var in struct{Username string `json:"username"`;DisplayName string `json:"display_name"`;Password string `json:"password"`}
 if !decode(w,r,&in)||!a.slot(w){return};defer func(){<-a.authSlots}()
 id,err:=a.Accounts.Register(r.Context(),in.Username,in.DisplayName,in.Password)
 if errors.Is(err,auth.ErrInvalidAccount){fail(w,400,"invalid_account");return}
 if errors.Is(err,auth.ErrUsernameTaken){fail(w,409,"username_unavailable");return}
 if err!=nil{fail(w,503,"unavailable");return}
 reply(w,201,map[string]string{"id":id})
}
func(a *API) login(w http.ResponseWriter,r *http.Request){
 var in struct{Username string `json:"username"`;Password string `json:"password"`}
 if !decode(w,r,&in)||!a.slot(w){return};defer func(){<-a.authSlots}()
 id,err:=a.Accounts.Login(r.Context(),in.Username,in.Password)
 if errors.Is(err,auth.ErrUnauthorized){fail(w,401,"invalid_credentials");return}
 if err!=nil{fail(w,503,"unavailable");return}
 token,err:=a.Sessions.Issue(r.Context(),id,24*time.Hour)
 if err!=nil{fail(w,503,"unavailable");return}
 reply(w,200,map[string]any{"token":token,"user_id":id,"expires_in":86400})
}
type userHandler func(http.ResponseWriter,*http.Request,string,string)
func(a *API) require(next userHandler)http.HandlerFunc{
 return func(w http.ResponseWriter,r *http.Request){
  headers:=r.Header.Values("Authorization")
  if len(headers)!=1||!strings.HasPrefix(headers[0],"Bearer "){fail(w,401,"unauthorized");return}
  token:=strings.TrimPrefix(headers[0],"Bearer ")
  actor,err:=a.Sessions.Authenticate(r.Context(),token)
  if errors.Is(err,auth.ErrUnauthorized){fail(w,401,"unauthorized");return}
  if err!=nil{fail(w,503,"unavailable");return}
  next(w,r,actor,token)
 }
}
func(a *API) logout(w http.ResponseWriter,r *http.Request,actor,token string){
 if a.Sessions.Revoke(r.Context(),token)!=nil{fail(w,503,"unavailable");return}
 reply(w,204,nil)
}
func communityError(w http.ResponseWriter,err error)bool{
 if err==nil{return false}
 if errors.Is(err,community.ErrInvalid){fail(w,400,"invalid_input")}else if errors.Is(err,community.ErrDenied){fail(w,403,"forbidden")}else{fail(w,503,"unavailable")}
 return true
}
func(a *API) listCommunities(w http.ResponseWriter,r *http.Request,actor,token string){
 v,err:=a.Communities.Communities(r.Context(),actor);if !communityError(w,err){reply(w,200,v)}
}
func(a *API) createCommunity(w http.ResponseWriter,r *http.Request,actor,token string){
 var in struct{Name string `json:"name"`};if !decode(w,r,&in){return}
 id,err:=a.Communities.Create(r.Context(),actor,in.Name);if !communityError(w,err){reply(w,201,map[string]string{"id":id})}
}
func(a *API) listChannels(w http.ResponseWriter,r *http.Request,actor,token string){
 id:=r.URL.Query().Get("community_id");if id==""{fail(w,400,"community_required");return}
 v,err:=a.Communities.Channels(r.Context(),actor,id);if !communityError(w,err){reply(w,200,v)}
}
func(a *API) createChannel(w http.ResponseWriter,r *http.Request,actor,token string){
 var in struct{CommunityID string `json:"community_id"`;Name string `json:"name"`};if !decode(w,r,&in){return}
 id,err:=a.Communities.CreateChannel(r.Context(),actor,in.CommunityID,in.Name);if !communityError(w,err){reply(w,201,map[string]string{"id":id})}
}
func(a *API) listMessages(w http.ResponseWriter,r *http.Request,actor,token string){
 id:=r.URL.Query().Get("channel_id");if id==""{fail(w,400,"channel_required");return}
 v,err:=a.Communities.Messages(r.Context(),actor,id);if !communityError(w,err){reply(w,200,v)}
}
func(a *API) sendMessage(w http.ResponseWriter,r *http.Request,actor,token string){
 var in struct{CommunityID string `json:"community_id"`;ChannelID string `json:"channel_id"`;Body string `json:"body"`; Attachments []string `json:"attachments"`};if !decode(w,r,&in){return}
 id,err:=a.Communities.SendMessageWithAttachments(r.Context(),actor,in.CommunityID,in.ChannelID,in.Body,in.Attachments);if !communityError(w,err){a.Hub.Publish(in.ChannelID);reply(w,201,map[string]string{"id":id})}
}
