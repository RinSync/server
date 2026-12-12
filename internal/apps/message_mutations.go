package apps

import (
 "bytes"
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "strings"
 "unicode/utf8"

 "github.com/RinSync/server/internal/federation"
)

type MessageMutation struct {
 Application string `json:"application"`
 Message string `json:"message_id"`
 Installation string `json:"installation_id"`
 Epoch uint64 `json:"epoch"`
 RequestID string `json:"request_id"`
 Kind string `json:"kind"`
 Body string `json:"body,omitempty"`
 Embeds []Embed `json:"embeds,omitempty"`
 Components []ActionRow `json:"components,omitempty"`
}
func mutationID(a MessageMutation)string{
 h:=sha256.Sum256([]byte("bot.message.mutate\x00"+a.Application+"\x00"+a.RequestID))
 return hex.EncodeToString(h[:])
}
func validMutation(a MessageMutation,origin,audience string)bool{
 if !resourceAt(a.Application,origin,"apps")||!resourceAt(a.Message,audience,"messages")||!resourceAt(a.Installation,audience,"installations")||a.Epoch==0||a.Epoch>9223372036854775807||!requestPattern.MatchString(a.RequestID){return false}
 switch a.Kind{
 case "edit":return utf8.ValidString(a.Body)&&!strings.ContainsRune(a.Body,0)&&strings.TrimSpace(a.Body)!=""&&len(a.Body)<=16384&&ValidateEmbeds(a.Embeds)&&ValidateComponents(a.Components)
 case "delete":return a.Body==""&&len(a.Embeds)==0&&len(a.Components)==0
 default:return false
 }
}

// ExecuteMutation locks the grant and the exact message owned by that grant.
// Deletion is a tombstone so previous action receipts and interactions survive.
func ExecuteMutation(ctx context.Context,tx *sql.Tx,origin,audience string,a MessageMutation)(string,error){
 if !validMutation(a,origin,audience){return "",ErrInvalid}
 var community string
 err:=tx.QueryRowContext(ctx,"SELECT i.community FROM app_installations i JOIN app_installation_scopes s ON s.installation_id=i.id AND s.scope='messages.write' WHERE i.id=$1 AND i.application=$2 AND i.epoch=$3 AND NOT i.revoked FOR SHARE OF i",a.Installation,a.Application,a.Epoch).Scan(&community)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 var channel string
 var deleted sql.NullTime
 err=tx.QueryRowContext(ctx,"SELECT channel_id,deleted_at FROM messages WHERE id=$1 AND community_id=$2 AND bot_installation_id=$3 FOR UPDATE",a.Message,community,a.Installation).Scan(&channel,&deleted)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",mutationID(a));err!=nil{return "",err}
 raw,err:=json.Marshal(a);if err!=nil{return "",err}
 hash:=sha256.Sum256(raw)
 var old []byte
 err=tx.QueryRowContext(ctx,"SELECT payload_hash FROM bot_message_mutations WHERE application_id=$1 AND request_id=$2",a.Application,a.RequestID).Scan(&old)
 if err==nil{if !bytes.Equal(old,hash[:]){return "",ErrConflict};return channel,nil}
 if !errors.Is(err,sql.ErrNoRows){return "",err}
 if deleted.Valid&&a.Kind!="delete"{return "",ErrConflict}
 if a.Kind=="edit"{
  if len(a.Components)>0{
   var allowed bool
   if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM app_installation_scopes WHERE installation_id=$1 AND scope='commands.receive')",a.Installation).Scan(&allowed);err!=nil{return "",err}
   if !allowed{return "",ErrDenied}
  }
  embeds,err:=encodeEmbeds(a.Embeds);if err!=nil{return "",err}
  components,err:=encodeComponents(a.Components);if err!=nil{return "",err}
  _,err=tx.ExecContext(ctx,"UPDATE messages SET body=$2,embeds=$3::jsonb,components=$4::jsonb,edited_at=now() WHERE id=$1",a.Message,a.Body,embeds,components)
  if err!=nil{return "",err}
 }else{
  // Existing body constraint requires nonempty content; remove original body.
  _,err=tx.ExecContext(ctx,"UPDATE messages SET body='[deleted]',embeds='[]'::jsonb,components='[]'::jsonb,deleted_at=COALESCE(deleted_at,now()) WHERE id=$1",a.Message)
  if err!=nil{return "",err}
 }
 _,err=tx.ExecContext(ctx,"INSERT INTO bot_message_mutations(application_id,request_id,payload_hash,message_id) VALUES($1,$2,$3,$4)",a.Application,a.RequestID,hash[:],a.Message)
 return channel,err
}

func SubmitMutation(ctx context.Context,db *sql.DB,origin,audience,application string,a MessageMutation)(string,string,bool,error){
 a.Application=application
 if db==nil||!validMutation(a,origin,audience){return "","",false,ErrInvalid}
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{return "","",false,err};defer tx.Rollback()
 id:=mutationID(a)
 if audience==origin{
  channel,err:=ExecuteMutation(ctx,tx,origin,audience,a);if err!=nil{return "","",false,err}
  return id,channel,false,tx.Commit()
 }
 payload,err:=json.Marshal(map[string]any{"version":"0.1","id":id,"origin":origin,"audience":audience,"type":"bot.message.mutate","data":a})
 if err!=nil{return "","",false,err}
 if err=federation.EnqueueOrdered(ctx,tx,origin,id,audience,a.Message,payload);err!=nil{return "","",false,err}
 return id,"",true,tx.Commit()
}
