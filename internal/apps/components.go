package apps

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net/url"
 "strings"
 "unicode/utf8"

 "github.com/RinSync/server/internal/federation"
)

type SelectOption struct {
 Label string `json:"label"`
 Value string `json:"value"`
}
type Component struct {
 Type string `json:"type"`
 CustomID string `json:"custom_id"`
 Label string `json:"label"`
 Style string `json:"style,omitempty"`
 Disabled bool `json:"disabled,omitempty"`
 Options []SelectOption `json:"options,omitempty"`
 MinValues *int `json:"min_values,omitempty"`
 MaxValues *int `json:"max_values,omitempty"`
}
type ActionRow struct { Components []Component `json:"components"` }

func componentText(s string,max int)bool{return utf8.ValidString(s)&&!strings.ContainsRune(s,0)&&strings.TrimSpace(s)!=""&&len(s)<=max}

func ValidateComponents(rows []ActionRow)bool{
 if len(rows)>5{return false}
 seen:=map[string]bool{}
 for _,row:=range rows{
  if len(row.Components)<1||len(row.Components)>5{return false}
  for _,c:=range row.Components{
   if !componentText(c.CustomID,100)||seen[c.CustomID]||!componentText(c.Label,80){return false}
   seen[c.CustomID]=true
   switch c.Type{
   case "button":
    if len(c.Options)!=0||c.MinValues!=nil||c.MaxValues!=nil{return false}
    switch c.Style{case "","primary","secondary","success","danger":default:return false}
   case "select":
    if len(row.Components)!=1||c.Style!=""||len(c.Options)<1||len(c.Options)>25{return false}
    min,max:=selectBounds(c);if min<0||max<1||min>max||max>len(c.Options){return false}
    values:=map[string]bool{}
    for _,o:=range c.Options{if !componentText(o.Label,100)||!componentText(o.Value,100)||values[o.Value]{return false};values[o.Value]=true}
   default:return false
   }
  }
 }
 b,err:=json.Marshal(rows);return err==nil&&len(b)<=32768
}

func selectBounds(c Component)(int,int){
 min,max:=1,1
 if c.MinValues!=nil{min=*c.MinValues}
 if c.MaxValues!=nil{max=*c.MaxValues}
 return min,max
}
func validSelectValues(c Component,values []string)bool{
 min,max:=selectBounds(c)
 if len(values)<min||len(values)>max{return false}
 offered:=map[string]bool{}
 for _,o:=range c.Options{offered[o.Value]=true}
 for _,v:=range values{if !offered[v]{return false};delete(offered,v)}
 return true
}
func encodeComponents(rows []ActionRow)(string,error){
 if !ValidateComponents(rows){return "",ErrInvalid}
 if rows==nil{rows=[]ActionRow{}}
 b,err:=json.Marshal(rows);return string(b),err
}

type ComponentInteraction struct {
 ID string `json:"interaction_id"`
 Application string `json:"application"`
 Installation string `json:"installation_id"`
 Community string `json:"community_id"`
 Channel string `json:"channel_id"`
 Actor string `json:"actor_id"`
 Message string `json:"message_id,omitempty"`
 Response string `json:"source_response_id,omitempty"`
 Followup string `json:"source_followup_id,omitempty"`
 CustomID string `json:"custom_id"`
 ComponentType string `json:"component_type"`
 Values []string `json:"values,omitempty"`
 Epoch uint64 `json:"epoch"`
}

func(s Installer) InvokeComponent(ctx context.Context,actor,message,customID string,values []string)(string,error){
 if s.DB==nil||!resourceAt(message,s.Origin,"messages")||!componentText(customID,100)||len(values)>25{return "",ErrInvalid}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 d:=ComponentInteraction{Actor:actor,Message:message,CustomID:customID,Values:values}
 var raw []byte
 err=tx.QueryRowContext(ctx,"SELECT m.community_id,m.channel_id,i.id,i.application,i.epoch,m.components FROM messages m JOIN app_installations i ON i.id=m.bot_installation_id AND i.community=m.community_id JOIN community_members u ON u.community_id=m.community_id AND u.user_id=$2 JOIN app_installation_scopes s ON s.installation_id=i.id AND s.scope='commands.receive' WHERE m.id=$1 AND m.deleted_at IS NULL AND NOT i.revoked FOR SHARE OF m,i,u",message,actor).Scan(&d.Community,&d.Channel,&d.Installation,&d.Application,&d.Epoch,&raw)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 var rows []ActionRow
 if json.Unmarshal(raw,&rows)!=nil||!ValidateComponents(rows){return "",ErrInvalid}
 var found *Component
 for _,row:=range rows{for _,c:=range row.Components{if c.CustomID==customID{copy:=c;found=&copy}}}
 if found==nil||found.Disabled{return "",ErrDenied}
 d.ComponentType=found.Type
 if found.Type=="button"&&len(values)!=0{return "",ErrInvalid}
 if found.Type=="select"{
  if !validSelectValues(*found,values){return "",ErrInvalid}
 }
 b:=make([]byte,16);if _,err=rand.Read(b);err!=nil{return "",err}
 eventID:=hex.EncodeToString(b);d.ID=s.Origin+"/interactions/"+eventID
 u,err:=url.Parse(d.Application);if err!=nil||!validResource(d.Application){return "",ErrInvalid}
 audience:="https://"+u.Host
 payload,err:=json.Marshal(map[string]any{"version":"0.1","id":eventID,"origin":s.Origin,"audience":audience,"type":"component.interaction","data":d});if err!=nil{return "",err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO command_interactions(id,installation_id,community_id,channel_id,actor_id,command_name,source_message_id) VALUES($1,$2,$3,$4,$5,'', $6)",d.ID,d.Installation,d.Community,d.Channel,actor,message);err!=nil{return "",err}
 if audience==s.Origin{err=AcceptComponent(ctx,tx,s.Origin,audience,eventID,payload,d)}else{err=federation.Enqueue(ctx,tx,s.Origin,eventID,audience,payload)}
 if err!=nil{return "",err};return d.ID,tx.Commit()
}

func AcceptComponent(ctx context.Context,tx *sql.Tx,origin,audience,id string,body []byte,d ComponentInteraction)error{
 if d.ID!=origin+"/interactions/"+id||!resourceAt(d.Application,audience,"apps")||!resourceAt(d.Installation,origin,"installations")||!resourceAt(d.Community,origin,"communities")||!resourceAt(d.Channel,origin,"channels")||!validComponentSource(d,origin)||!componentText(d.CustomID,100)||d.Actor==""||d.Epoch==0{return federation.ErrInvalidAction}
 if d.ComponentType=="button"{if len(d.Values)!=0{return federation.ErrInvalidAction}}else if d.ComponentType=="select"{if len(d.Values)>25{return federation.ErrInvalidAction};seen:=map[string]bool{};for _,v:=range d.Values{if !componentText(v,100)||seen[v]{return federation.ErrInvalidAction};seen[v]=true}}else{return federation.ErrInvalidAction}
 if _,err:=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",d.Installation);err!=nil{return err}
 _,err:=tx.ExecContext(ctx,"INSERT INTO bot_events(origin,event_id,application_id,body) SELECT $1,$2,a.id,$4::jsonb FROM applications a JOIN application_scopes s ON s.application_id=a.id AND s.scope='commands.receive' WHERE a.id=$3 AND NOT a.disabled AND NOT EXISTS(SELECT 1 FROM remote_installation_revocations WHERE installation_id=$5 AND origin=$1 AND application_id=$3) ON CONFLICT DO NOTHING",origin,id,d.Application,string(body),d.Installation)
 return err
}
