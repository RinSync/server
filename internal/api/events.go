package api

import (
 "context"
 "net/http"
 "time"
 "sync"
 "encoding/json"
 "errors"

 "github.com/RinSync/server/internal/auth"
)

// Hub sends invalidation signals only, never message bodies. Clients must
// fetch messages through the existing membership-checked REST endpoint.
type Hub struct {
 mu sync.Mutex
 listeners map[string]map[chan struct{}]struct{}
 count int
}
func NewHub()*Hub{return &Hub{listeners:make(map[string]map[chan struct{}]struct{})}}
func(h *Hub) Subscribe(channel string)(<-chan struct{},func(),bool){
 h.mu.Lock();defer h.mu.Unlock()
 if h.count>=1024{return nil,func(){},false}
 c:=make(chan struct{},1)
 if h.listeners[channel]==nil{h.listeners[channel]=make(map[chan struct{}]struct{})}
 h.listeners[channel][c]=struct{}{};h.count++
 return c,func(){h.mu.Lock();defer h.mu.Unlock();if _,ok:=h.listeners[channel][c];ok{delete(h.listeners[channel],c);h.count--;if len(h.listeners[channel])==0{delete(h.listeners,channel)}}},true
}
func(h *Hub) Publish(channel string){
 h.mu.Lock();defer h.mu.Unlock()
 for c:=range h.listeners[channel]{select{case c<-struct{}{}:default:}}
}
func(a *API) canRead(ctx context.Context,actor,channel string)(bool,error){
 var allowed bool
 err:=a.Communities.DB.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM channels c JOIN community_members m ON m.community_id=c.community_id WHERE c.id=$1 AND m.user_id=$2)",channel,actor).Scan(&allowed)
 return allowed,err
}
func(a *API) events(w http.ResponseWriter,r *http.Request,actor,token string){
 channel:=r.URL.Query().Get("channel_id")
 if channel==""||len(channel)>2048{fail(w,400,"channel_required");return}
 ok,err:=a.canRead(r.Context(),actor,channel)
 if err!=nil{fail(w,503,"unavailable");return};if !ok{fail(w,403,"forbidden");return}
 events,unsubscribe,ok:=a.Hub.Subscribe(channel)
 if !ok{fail(w,429,"stream_limit");return};defer unsubscribe()
 controller:=http.NewResponseController(w)
 w.Header().Set("Content-Type","text/event-stream")
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Accel-Buffering","no")
 w.Header().Set("X-Content-Type-Options","nosniff")
 write:=func(kind string)bool{
  if controller.SetWriteDeadline(time.Now().Add(5*time.Second))!=nil{return false}
  b,_:=json.Marshal(map[string]string{"type":kind})
  if _,err:=w.Write(append(append([]byte("data: "),b...), '\n','\n'));err!=nil{return false}
  return controller.Flush()==nil
 }
 if !write("ready"){return}
 timer:=time.NewTicker(10*time.Second);defer timer.Stop()
 lifetime:=time.NewTimer(55*time.Second);defer lifetime.Stop()
 for{
  kind:="changed"
  select{case <-r.Context().Done():return;case <-lifetime.C:return;case <-timer.C:kind="heartbeat";case <-events:}
  id,err:=a.Sessions.Authenticate(r.Context(),token)
  if errors.Is(err,auth.ErrUnauthorized)||err!=nil||id!=actor{return}
  ok,err:=a.canRead(r.Context(),actor,channel)
  if err!=nil||!ok{return}
  if !write(kind){return}
 }
}
