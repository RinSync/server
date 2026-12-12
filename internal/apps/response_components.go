package apps

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net/url"

 "github.com/RinSync/server/internal/federation"
)

// InvokeResponseComponent accepts only a persisted response or follow-up visible
// to the authenticated user. No application or channel identity is client supplied.
func(s Installer) InvokeResponseComponent(ctx context.Context,actor,source,customID string,values []string)(string,error){
 if s.DB==nil||actor==""||!componentText(customID,100)||len(values)>25{return "",ErrInvalid}
 initial:=resourceAt(source,s.Origin,"interactions")
 if !initial&&!resourceAt(source,s.Origin,"interaction-followups"){return "",ErrInvalid}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 d:=ComponentInteraction{Actor:actor,CustomID:customID,Values:values}
 var raw []byte
 var responseID,followupID sql.NullString
 if initial{
  d.Response=source
  responseID=sql.NullString{String:source,Valid:true}
  err=tx.QueryRowContext(ctx,"SELECT c.community_id,c.channel_id,i.id,i.application,i.epoch,r.components FROM interaction_responses r JOIN command_interactions c ON c.id=r.interaction_id JOIN app_installations i ON i.id=c.installation_id AND i.community=c.community_id JOIN community_members u ON u.community_id=c.community_id AND u.user_id=$2 JOIN app_installation_scopes sc ON sc.installation_id=i.id AND sc.scope='commands.receive' WHERE r.interaction_id=$1 AND r.state='responded' AND NOT i.revoked AND (NOT r.ephemeral OR c.actor_id=$2) FOR SHARE OF r,c,i,u",source,actor).Scan(&d.Community,&d.Channel,&d.Installation,&d.Application,&d.Epoch,&raw)
 }else{
  d.Followup=source
  followupID=sql.NullString{String:source,Valid:true}
  err=tx.QueryRowContext(ctx,"SELECT c.community_id,c.channel_id,i.id,i.application,i.epoch,f.components FROM interaction_followups f JOIN command_interactions c ON c.id=f.interaction_id JOIN app_installations i ON i.id=c.installation_id AND i.community=c.community_id JOIN community_members u ON u.community_id=c.community_id AND u.user_id=$2 JOIN app_installation_scopes sc ON sc.installation_id=i.id AND sc.scope='commands.receive' WHERE f.id=$1 AND NOT i.revoked AND (NOT f.ephemeral OR c.actor_id=$2) FOR SHARE OF f,c,i,u",source,actor).Scan(&d.Community,&d.Channel,&d.Installation,&d.Application,&d.Epoch,&raw)
 }
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 var rows []ActionRow
 if json.Unmarshal(raw,&rows)!=nil||!ValidateComponents(rows){return "",ErrInvalid}
 found:=false
 for _,row:=range rows{for _,c:=range row.Components{
  if c.CustomID!=customID{continue}
  if c.Disabled{return "",ErrDenied}
  if c.Type=="button"&&len(values)!=0||c.Type=="select"&&!validSelectValues(c,values){return "",ErrInvalid}
  d.ComponentType=c.Type;found=true
 }}
 if !found{return "",ErrDenied}
 b:=make([]byte,16);if _,err=rand.Read(b);err!=nil{return "",err}
 eventID:=hex.EncodeToString(b);d.ID=s.Origin+"/interactions/"+eventID
 u,err:=url.Parse(d.Application);if err!=nil||!validResource(d.Application){return "",ErrInvalid}
 audience:="https://"+u.Host
 payload,err:=json.Marshal(map[string]any{"version":"0.1","id":eventID,"origin":s.Origin,"audience":audience,"type":"component.interaction","data":d});if err!=nil{return "",err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO command_interactions(id,installation_id,community_id,channel_id,actor_id,command_name,source_response_id,source_followup_id) VALUES($1,$2,$3,$4,$5,'',$6,$7)",d.ID,d.Installation,d.Community,d.Channel,actor,responseID,followupID);err!=nil{return "",err}
 if audience==s.Origin{err=AcceptComponent(ctx,tx,s.Origin,audience,eventID,payload,d)}else{err=federation.Enqueue(ctx,tx,s.Origin,eventID,audience,payload)}
 if err!=nil{return "",err};return d.ID,tx.Commit()
}

func validComponentSource(d ComponentInteraction,origin string)bool{
 count:=0
 if d.Message!=""{if !resourceAt(d.Message,origin,"messages"){return false};count++}
 if d.Response!=""{if !resourceAt(d.Response,origin,"interactions"){return false};count++}
 if d.Followup!=""{if !resourceAt(d.Followup,origin,"interaction-followups"){return false};count++}
 return count==1
}
