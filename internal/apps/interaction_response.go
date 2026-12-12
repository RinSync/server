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

type ResponseAction struct {
 Application string `json:"application"`
 Interaction string `json:"interaction_id"`
 RequestID string `json:"request_id"`
 Kind string `json:"kind"`
 Ephemeral bool `json:"ephemeral"`
 Body string `json:"body"`
 Embeds []Embed `json:"embeds,omitempty"`
 Components []ActionRow `json:"components,omitempty"`
 Modal *Modal `json:"modal,omitempty"`
}

func responseID(a ResponseAction)string{
 h:=sha256.Sum256([]byte("interaction.response\x00"+a.Application+"\x00"+a.RequestID))
 return hex.EncodeToString(h[:])
}
func validResponse(a ResponseAction,origin,audience string)bool{
 if !resourceAt(a.Application,origin,"apps")||!resourceAt(a.Interaction,audience,"interactions")||!requestPattern.MatchString(a.RequestID){return false}
 if a.Kind=="modal"{return a.Body==""&&len(a.Embeds)==0&&len(a.Components)==0&&!a.Ephemeral&&ValidateModal(a.Modal)}
 if a.Modal!=nil{return false}
 switch a.Kind{
 case "defer","delete_reply":return a.Body==""&&len(a.Embeds)==0&&len(a.Components)==0
 case "reply","edit_reply","follow_up":return utf8.ValidString(a.Body)&&strings.TrimSpace(a.Body)!=""&&len(a.Body)<=16384&&ValidateEmbeds(a.Embeds)&&ValidateComponents(a.Components)
 default:return false
 }
}

// ExecuteResponse authorizes against the original interaction, not caller-selected
// channel or user identifiers. Row locks serialize state transitions and revocation.
func ExecuteResponse(ctx context.Context,tx *sql.Tx,origin,audience string,a ResponseAction)error{
 if !validResponse(a,origin,audience){return ErrInvalid}
 var installation string
 err:=tx.QueryRowContext(ctx,"SELECT i.id FROM command_interactions c JOIN app_installations i ON i.id=c.installation_id JOIN app_installation_scopes s ON s.installation_id=i.id WHERE c.id=$1 AND i.application=$2 AND NOT i.revoked AND s.scope='commands.receive' FOR UPDATE OF c FOR SHARE OF i",a.Interaction,a.Application).Scan(&installation)
 if errors.Is(err,sql.ErrNoRows){return ErrDenied};if err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",responseID(a));err!=nil{return err}
 encoded,err:=json.Marshal(a);if err!=nil{return err}
 hash:=sha256.Sum256(encoded)
 var old []byte
 err=tx.QueryRowContext(ctx,"SELECT payload_hash FROM interaction_response_requests WHERE application_id=$1 AND request_id=$2",a.Application,a.RequestID).Scan(&old)
 if err==nil{if !bytes.Equal(old,hash[:]){return ErrConflict};return nil}
 if !errors.Is(err,sql.ErrNoRows){return err}
 var fresh bool
 if err=tx.QueryRowContext(ctx,"SELECT created_at>now()-interval '15 minutes' FROM command_interactions WHERE id=$1",a.Interaction).Scan(&fresh);err!=nil{return err}
 if !fresh{return ErrDenied}
 if a.Kind=="modal"{
  if err=OpenModal(ctx,tx,a.Interaction,a.Modal);err!=nil{return err}
  _,err=tx.ExecContext(ctx,"INSERT INTO interaction_response_requests(application_id,request_id,payload_hash) VALUES($1,$2,$3)",a.Application,a.RequestID,hash[:])
  return err
 }
 var modalOpened bool
 if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM interaction_modals WHERE interaction_id=$1)",a.Interaction).Scan(&modalOpened);err!=nil{return err}
 if modalOpened{return ErrConflict}
 embeds,err:=encodeEmbeds(a.Embeds);if err!=nil{return err}
 components,err:=encodeComponents(a.Components);if err!=nil{return err}
 var state string
 var ephemeral bool
 err=tx.QueryRowContext(ctx,"SELECT state,ephemeral FROM interaction_responses WHERE interaction_id=$1",a.Interaction).Scan(&state,&ephemeral)
 if errors.Is(err,sql.ErrNoRows){
  if a.Kind!="reply"&&a.Kind!="defer"{return ErrConflict}
  next:="responded";if a.Kind=="defer"{next="deferred"}
  _,err=tx.ExecContext(ctx,"INSERT INTO interaction_responses(interaction_id,state,ephemeral,body,embeds,components) VALUES($1,$2,$3,$4,$5::jsonb,$6::jsonb)",a.Interaction,next,a.Ephemeral,a.Body,embeds,components)
 }else if err==nil{
  // Visibility of the initial response is immutable; follow-ups may be
  // more restrictive but must not widen an ephemeral interaction.
  switch a.Kind{
  case "reply":
   if state!="deferred"||ephemeral!=a.Ephemeral{return ErrConflict}
   _,err=tx.ExecContext(ctx,"UPDATE interaction_responses SET state='responded',body=$2,embeds=$3::jsonb,components=$4::jsonb,updated_at=now() WHERE interaction_id=$1",a.Interaction,a.Body,embeds,components)
  case "edit_reply":
   if state!="responded"||ephemeral!=a.Ephemeral{return ErrConflict}
   _,err=tx.ExecContext(ctx,"UPDATE interaction_responses SET body=$2,embeds=$3::jsonb,components=$4::jsonb,updated_at=now() WHERE interaction_id=$1",a.Interaction,a.Body,embeds,components)
  case "delete_reply":
   if state!="responded"||ephemeral!=a.Ephemeral{return ErrConflict}
   _,err=tx.ExecContext(ctx,"UPDATE interaction_responses SET state='deleted',body='',embeds='[]'::jsonb,components='[]'::jsonb,updated_at=now() WHERE interaction_id=$1",a.Interaction)
  case "follow_up":
   if (state!="responded"&&state!="deleted")||(ephemeral&&!a.Ephemeral){return ErrConflict}
   var count int
   if err=tx.QueryRowContext(ctx,"SELECT count(*) FROM interaction_followups WHERE interaction_id=$1",a.Interaction).Scan(&count);err!=nil{return err}
   if count>=100{return ErrConflict}
   _,err=tx.ExecContext(ctx,"INSERT INTO interaction_followups(id,interaction_id,ephemeral,body,embeds,components) VALUES($1,$2,$3,$4,$5::jsonb,$6::jsonb)",audience+"/interaction-followups/"+responseID(a),a.Interaction,a.Ephemeral,a.Body,embeds,components)
  default:return ErrConflict
  }
 }
 if err!=nil{return err}
 _,err=tx.ExecContext(ctx,"INSERT INTO interaction_response_requests(application_id,request_id,payload_hash) VALUES($1,$2,$3)",a.Application,a.RequestID,hash[:])
 return err
}

func SubmitResponse(ctx context.Context,db *sql.DB,origin,audience,application string,a ResponseAction)(string,bool,error){
 a.Application=application
 if db==nil||!validResponse(a,origin,audience){return "",false,ErrInvalid}
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{return "",false,err};defer tx.Rollback()
 id:=responseID(a)
 if audience==origin{
  if err=ExecuteResponse(ctx,tx,origin,audience,a);err!=nil{return "",false,err}
  return id,false,tx.Commit()
 }
 // Only an interaction actually delivered to this bot may be answered.
 var exists bool
 err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM bot_events WHERE origin=$1 AND application_id=$2 AND body->>'type' IN ('interaction.created','component.interaction','modal.submitted') AND body->'data'->>'interaction_id'=$3)",audience,application,a.Interaction).Scan(&exists)
 if err!=nil{return "",false,err};if !exists{return "",false,ErrDenied}
 payload,err:=json.Marshal(map[string]any{"version":"0.1","id":id,"origin":origin,"audience":audience,"type":"interaction.response","data":a})
 if err!=nil{return "",false,err}
 if err=federation.EnqueueOrdered(ctx,tx,origin,id,audience,a.Interaction,payload);err!=nil{return "",false,err}
 return id,true,tx.Commit()
}

type InteractionResponse struct {
 State string `json:"state"`
 Ephemeral bool `json:"ephemeral"`
 Body string `json:"body"`
 Embeds []Embed `json:"embeds,omitempty"`
 Components []ActionRow `json:"components,omitempty"`
}

// ReadResponse permits only the original invoker for ephemeral responses.
// Public responses may be read by current members of the originating community.
func(s Installer) ReadResponse(ctx context.Context,actor,id string)(InteractionResponse,error){
 if s.DB==nil||!resourceAt(id,s.Origin,"interactions"){return InteractionResponse{},ErrInvalid}
 var out InteractionResponse
 var raw,controls []byte
 err:=s.DB.QueryRowContext(ctx,"SELECT COALESCE(r.state,'pending'),COALESCE(r.ephemeral,false),COALESCE(r.body,''),COALESCE(r.embeds,'[]'::jsonb),CASE WHEN i.revoked THEN '[]'::jsonb ELSE COALESCE(r.components,'[]'::jsonb) END FROM command_interactions c JOIN app_installations i ON i.id=c.installation_id JOIN community_members m ON m.community_id=c.community_id AND m.user_id=$2 LEFT JOIN interaction_responses r ON r.interaction_id=c.id WHERE c.id=$1 AND (c.actor_id=$2 OR (r.state IN ('responded','deleted') AND NOT r.ephemeral))",id,actor).Scan(&out.State,&out.Ephemeral,&out.Body,&raw,&controls)
 if errors.Is(err,sql.ErrNoRows){return out,ErrDenied}
 if err!=nil{return out,err};if err=json.Unmarshal(raw,&out.Embeds);err!=nil{return out,err}
 err=json.Unmarshal(controls,&out.Components)
 return out,err
}
