package apps

import (
 "bytes"
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "regexp"
 "strings"
 "unicode/utf8"

 "github.com/RinSync/server/internal/federation"
)

type SendAction struct {
 Application string `json:"application"`
 Installation string `json:"installation_id"`
 Community string `json:"community_id"`
 Channel string `json:"channel_id"`
 Epoch uint64 `json:"epoch"`
 RequestID string `json:"request_id"`
 Body string `json:"body"`
 Embeds []Embed `json:"embeds,omitempty"`
 Components []ActionRow `json:"components,omitempty"`
}
var requestPattern=regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")

func resourceAt(id,origin,kind string)bool{
 prefix:=origin+"/"+kind+"/"
 return validResource(id)&&strings.HasPrefix(id,prefix)&&len(id)>len(prefix)
}
func actionID(a SendAction)string{
 sum:=sha256.Sum256([]byte("bot.send\x00"+a.Application+"\x00"+a.RequestID))
 return hex.EncodeToString(sum[:])
}
func validAction(a SendAction,origin,audience string)bool{
 return resourceAt(a.Application,origin,"apps")&&resourceAt(a.Installation,audience,"installations")&&resourceAt(a.Community,audience,"communities")&&resourceAt(a.Channel,audience,"channels")&&a.Epoch>0&&a.Epoch<=9223372036854775807&&requestPattern.MatchString(a.RequestID)&&utf8.ValidString(a.Body)&&strings.TrimSpace(a.Body)!=""&&len(a.Body)<=16384&&ValidateEmbeds(a.Embeds)&&ValidateComponents(a.Components)
}

// ExecuteSend runs only after authenticating the application authority.
// Installation and channel are locked and checked in the message transaction.
func ExecuteSend(ctx context.Context,tx *sql.Tx,origin,audience string,a SendAction)(string,error){
 if !validAction(a,origin,audience){return "",ErrInvalid}
 var epoch int64
 var revoked bool
 err:=tx.QueryRowContext(ctx,"SELECT epoch,revoked FROM app_installations WHERE id=$1 AND community=$2 AND application=$3 FOR SHARE",a.Installation,a.Community,a.Application).Scan(&epoch,&revoked)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 if revoked||uint64(epoch)!=a.Epoch{return "",ErrDenied}
 var allowed bool
 err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM app_installation_scopes WHERE installation_id=$1 AND scope='messages.write')",a.Installation).Scan(&allowed)
 if err!=nil{return "",err};if !allowed{return "",ErrDenied}
 var channel string
 err=tx.QueryRowContext(ctx,"SELECT id FROM channels WHERE id=$1 AND community_id=$2 FOR SHARE",a.Channel,a.Community).Scan(&channel)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 // Serialize identical request IDs across concurrent local workers.
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",actionID(a));err!=nil{return "",err}
 encoded,err:=json.Marshal(a);if err!=nil{return "",err}
 hash:=sha256.Sum256(encoded)
 var old []byte
 var message string
 err=tx.QueryRowContext(ctx,"SELECT payload_hash,message_id FROM bot_actions WHERE application_id=$1 AND request_id=$2",a.Application,a.RequestID).Scan(&old,&message)
 if err==nil{if !bytes.Equal(old,hash[:]){return "",ErrConflict};return message,nil}
 if !errors.Is(err,sql.ErrNoRows){return "",err}
 message=audience+"/messages/"+actionID(a)
 embeds,err:=encodeEmbeds(a.Embeds);if err!=nil{return "",err}
 components,err:=encodeComponents(a.Components);if err!=nil{return "",err}
 if len(a.Components)>0{
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM app_installation_scopes WHERE installation_id=$1 AND scope='commands.receive')",a.Installation).Scan(&allowed);err!=nil{return "",err}
  if !allowed{return "",ErrDenied}
 }
 _,err=tx.ExecContext(ctx,"INSERT INTO messages(id,community_id,channel_id,bot_installation_id,body,embeds,components) VALUES($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb)",message,a.Community,a.Channel,a.Installation,a.Body,embeds,components)
 if err!=nil{return "",err}
 _,err=tx.ExecContext(ctx,"INSERT INTO bot_actions(application_id,request_id,payload_hash,message_id) VALUES($1,$2,$3,$4)",a.Application,a.RequestID,hash[:],message)
 return message,err
}

// SubmitSend accepts a request from an authenticated local bot. Remote sends
// return a queue receipt, not confirmation that the message was created.
func SubmitSend(ctx context.Context,db *sql.DB,origin,audience,application string,a SendAction)(string,bool,error){
 a.Application=application
 if db==nil||!validAction(a,origin,audience){return "",false,ErrInvalid}
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{return "",false,err};defer tx.Rollback()
 if audience==origin{
  message,err:=ExecuteSend(ctx,tx,origin,audience,a);if err!=nil{return "",false,err}
  return message,false,tx.Commit()
 }
 id:=actionID(a)
 payload,err:=json.Marshal(map[string]any{"version":"0.1","id":id,"origin":origin,"audience":audience,"type":"bot.message.send","data":a})
 if err!=nil{return "",false,err}
 if err=federation.EnqueueOrdered(ctx,tx,origin,id,audience,audience+"/messages/"+id,payload);err!=nil{return "",false,err}
 return id,true,tx.Commit()
}

func ProjectEvent(ctx context.Context,tx *sql.Tx,origin,audience,id string,body []byte)error{
 var e struct{Type string `json:"type"`;Data json.RawMessage `json:"data"`}
 if err:=json.Unmarshal(body,&e);err!=nil{return ErrInvalid}
 if e.Type=="installation.revoked" {var d Revocation;if json.Unmarshal(e.Data,&d)!=nil{return ErrInvalid};return AcceptRevocation(ctx,tx,origin,audience,d)}
 if e.Type=="bot.message.mutate"{
  var a MessageMutation
  d:=json.NewDecoder(bytes.NewReader(e.Data));d.DisallowUnknownFields()
  if d.Decode(&a)!=nil||id!=mutationID(a){return federation.ErrInvalidAction}
  _,err:=ExecuteMutation(ctx,tx,origin,audience,a)
  if errors.Is(err,ErrDenied){return federation.ErrForbidden}
  if errors.Is(err,ErrInvalid){return federation.ErrInvalidAction}
  if errors.Is(err,ErrConflict){return federation.ErrEventConflict}
  return err
 }
 if e.Type=="modal.submitted"{var d ModalSubmission;if json.Unmarshal(e.Data,&d)!=nil{return federation.ErrInvalidAction};return AcceptModalSubmission(ctx,tx,origin,audience,id,body,d)}
 if e.Type=="component.interaction"{var d ComponentInteraction;if json.Unmarshal(e.Data,&d)!=nil{return federation.ErrInvalidAction};return AcceptComponent(ctx,tx,origin,audience,id,body,d)}
 if e.Type=="interaction.created"{var d Interaction;if json.Unmarshal(e.Data,&d)!=nil{return federation.ErrInvalidAction};return AcceptInteraction(ctx,tx,origin,audience,id,body,d)}
 if e.Type=="interaction.response"{
  var a ResponseAction
  d:=json.NewDecoder(bytes.NewReader(e.Data));d.DisallowUnknownFields()
  if d.Decode(&a)!=nil||id!=responseID(a){return federation.ErrInvalidAction}
  err:=ExecuteResponse(ctx,tx,origin,audience,a)
  if errors.Is(err,ErrDenied){return federation.ErrForbidden}
  if errors.Is(err,ErrInvalid){return federation.ErrInvalidAction}
  if errors.Is(err,ErrConflict){return federation.ErrEventConflict}
  return err
 }
 if e.Type!="bot.message.send"{return AcceptBotEvent(ctx,tx,origin,audience,id,body)}
 var a SendAction
 d:=json.NewDecoder(bytes.NewReader(e.Data));d.DisallowUnknownFields()
 if d.Decode(&a)!=nil||id!=actionID(a){return federation.ErrInvalidAction}
 _,err:=ExecuteSend(ctx,tx,origin,audience,a)
 if errors.Is(err,ErrDenied){return federation.ErrForbidden}
 if errors.Is(err,ErrInvalid){return federation.ErrInvalidAction}
 if errors.Is(err,ErrConflict){return federation.ErrEventConflict}
 return err
}
