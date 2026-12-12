package apps

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "net/url"
 "strings"

 "github.com/RinSync/server/internal/federation"
 "github.com/RinSync/server/internal/media"
)

type MessageEvent struct {
 Application string `json:"application"`
 Installation string `json:"installation_id"`
 Community string `json:"community_id"`
 Channel string `json:"channel_id"`
 Message string `json:"message_id"`
 Author string `json:"author_id"`
 Body string `json:"body"`
 Epoch uint64 `json:"epoch"`
 Attachments []media.Attachment `json:"attachments,omitempty"`
}

// FanoutMessage executes within the transaction that saves a user message.
// Only installations explicitly granted messages.read receive message bodies.
func FanoutMessage(ctx context.Context,tx *sql.Tx,origin,community,channel,message,author,body string)error{
 var attachments []media.Attachment
 ar,err:=tx.QueryContext(ctx,"SELECT id,filename,content_type,size_bytes,encode(sha256,'hex') FROM media_uploads WHERE message_id=$1 ORDER BY id",message)
 if err!=nil{return err}
 for ar.Next(){var a media.Attachment;if err=ar.Scan(&a.ID,&a.Filename,&a.ContentType,&a.Size,&a.SHA256);err!=nil{ar.Close();return err};attachments=append(attachments,a)}
 err=ar.Err();ar.Close();if err!=nil{return err}
 rows,err:=tx.QueryContext(ctx,"SELECT i.id,i.application,i.epoch FROM app_installations i JOIN app_installation_scopes s ON s.installation_id=i.id WHERE i.community=$1 AND NOT i.revoked AND s.scope='messages.read' ORDER BY i.id FOR SHARE OF i",community)
 if err!=nil{return err}
 var events []MessageEvent
 for rows.Next(){
  e:=MessageEvent{Community:community,Channel:channel,Message:message,Author:author,Body:body,Attachments:attachments}
  if err=rows.Scan(&e.Installation,&e.Application,&e.Epoch);err!=nil{rows.Close();return err}
  events=append(events,e)
 }
 err=rows.Err();rows.Close();if err!=nil{return err}
 for _,e:=range events{
  u,err:=url.Parse(e.Application);if err!=nil||!validResource(e.Application){return ErrInvalid}
  audience:="https://"+u.Host
  digest:=sha256.Sum256([]byte(message+"\x00"+e.Installation))
  id:=hex.EncodeToString(digest[:])
  payload,err:=json.Marshal(map[string]any{"version":"0.1","id":id,"origin":origin,"audience":audience,"type":"message.created","data":e})
  if err!=nil{return err}
  if audience==origin{
   if _,err=tx.ExecContext(ctx,"INSERT INTO bot_events(origin,event_id,application_id,body) SELECT $1,$2,id,$4::jsonb FROM applications WHERE id=$3 AND NOT disabled ON CONFLICT DO NOTHING",origin,id,e.Application,string(payload));err!=nil{return err}
  }else if err=federation.Enqueue(ctx,tx,origin,id,audience,payload);err!=nil{return err}
 }
 return nil
}

// AcceptBotEvent projects an authenticated federation event into a local bot
// queue. The authenticated origin must own the community, installation and message.
func AcceptBotEvent(ctx context.Context,tx *sql.Tx,origin,audience,id string,body []byte)error{
 var e struct{Type string `json:"type"`;Data MessageEvent `json:"data"`}
 if json.Unmarshal(body,&e)!=nil||e.Type!="message.created"{return nil}
 d:=e.Data
 if !strings.HasPrefix(d.Application,audience+"/apps/")||!strings.HasPrefix(d.Community,origin+"/communities/")||!strings.HasPrefix(d.Installation,origin+"/installations/")||!strings.HasPrefix(d.Channel,origin+"/channels/")||!strings.HasPrefix(d.Message,origin+"/messages/")||d.Epoch==0||len(d.Body)==0||len(d.Body)>16384{return ErrInvalid}
 if len(d.Attachments)>media.MaxAttachments{return federation.ErrInvalidAction}
 seen:=map[string]bool{}
 for _,a:=range d.Attachments{
  h,err:=hex.DecodeString(a.SHA256)
  if !resourceAt(a.ID,origin,"attachments")||seen[a.ID]||a.Size<1||a.Size>media.MaxBytes||len(h)!=32||err!=nil||len(a.Filename)==0||len(a.Filename)>255||len(a.ContentType)>255{return federation.ErrInvalidAction}
  seen[a.ID]=true
 }
 if _,err:=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",d.Installation);err!=nil{return err}
 _,err:=tx.ExecContext(ctx,"INSERT INTO bot_events(origin,event_id,application_id,body) SELECT $1,$2,id,$4::jsonb FROM applications WHERE id=$3 AND NOT disabled AND NOT EXISTS(SELECT 1 FROM remote_installation_revocations WHERE installation_id=$5 AND origin=$1 AND application_id=$3) ON CONFLICT DO NOTHING",origin,id,d.Application,string(body),d.Installation)
 return err
}
