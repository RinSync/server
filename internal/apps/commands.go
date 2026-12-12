package apps

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net/url"
 "regexp"
 "strings"
 "unicode/utf8"

 "github.com/RinSync/server/internal/federation"
)

type Command struct {
 Name string `json:"name"`
 Description string `json:"description"`
 Options []CommandOption `json:"options,omitempty"`
}
var commandName=regexp.MustCompile("^[a-z0-9_-]{1,32}$")

func validateCommands(commands []Command)bool{
 if len(commands)>100{return false}
 seen:=map[string]bool{}
 for _,c:=range commands{
  if !commandName.MatchString(c.Name)||seen[c.Name]||!utf8.ValidString(c.Description)||strings.TrimSpace(c.Description)==""||len(c.Description)>256||!validOptions(c.Options){return false}
  seen[c.Name]=true
 }
 return true
}

// ReplaceCommands requires an authenticated application identity, never a user-supplied app ID.
func(r Registry) ReplaceCommands(ctx context.Context,application string,commands []Command)error{
 if r.DB==nil||!resourceAt(application,r.Origin,"apps")||commands==nil||!validateCommands(commands){return ErrInvalid}
 tx,err:=r.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var id string
 err=tx.QueryRowContext(ctx,"SELECT id FROM applications WHERE id=$1 AND NOT disabled FOR UPDATE",application).Scan(&id)
 if errors.Is(err,sql.ErrNoRows){return ErrDenied};if err!=nil{return err}
 var allowed bool
 if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM application_scopes WHERE application_id=$1 AND scope='commands.receive')",id).Scan(&allowed);err!=nil{return err}
 if !allowed{return ErrDenied}
 if _,err=tx.ExecContext(ctx,"DELETE FROM application_commands WHERE application_id=$1",id);err!=nil{return err}
 for _,c:=range commands{
  options,err:=encodeOptions(c.Options);if err!=nil{return err}
  if _,err=tx.ExecContext(ctx,"INSERT INTO application_commands(application_id,name,description,options) VALUES($1,$2,$3,$4::jsonb)",id,c.Name,c.Description,options);err!=nil{return err}
 }
 return tx.Commit()
}

type Interaction struct {
 ID string `json:"interaction_id"`
 Application string `json:"application"`
 Installation string `json:"installation_id"`
 Community string `json:"community_id"`
 Channel string `json:"channel_id"`
 Actor string `json:"actor_id"`
 Name string `json:"name"`
 Epoch uint64 `json:"epoch"`
 Arguments map[string]json.RawMessage `json:"arguments,omitempty"`
}

// Invoke checks membership and the installation's approved command snapshot.
// Arguments are validated against the approved snapshot.
func(s Installer) Invoke(ctx context.Context,actor,community,channel,installation,name string,args map[string]json.RawMessage)(string,error){
 if s.DB==nil||!resourceAt(community,s.Origin,"communities")||!resourceAt(channel,s.Origin,"channels")||!resourceAt(installation,s.Origin,"installations")||!commandName.MatchString(name){return "",ErrInvalid}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 var member string
 err=tx.QueryRowContext(ctx,"SELECT user_id FROM community_members WHERE community_id=$1 AND user_id=$2 FOR SHARE",community,actor).Scan(&member)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 var ch string
 err=tx.QueryRowContext(ctx,"SELECT id FROM channels WHERE id=$1 AND community_id=$2 FOR SHARE",channel,community).Scan(&ch)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 d:=Interaction{Installation:installation,Community:community,Channel:channel,Actor:actor,Name:name,Arguments:args}
 var rawOptions []byte
 err=tx.QueryRowContext(ctx,"SELECT i.application,i.epoch,c.options FROM app_installations i JOIN app_installation_scopes s ON s.installation_id=i.id JOIN installation_commands c ON c.installation_id=i.id WHERE i.id=$1 AND i.community=$2 AND NOT i.revoked AND s.scope='commands.receive' AND c.name=$3 FOR SHARE OF i",installation,community,name).Scan(&d.Application,&d.Epoch,&rawOptions)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 options,err:=decodeOptions(rawOptions);if err!=nil{return "",err}
 if !ValidateArguments(options,args){return "",ErrInvalid}
 if err=checkReferences(ctx,tx,community,options,args);err!=nil{return "",err}
 if args==nil{args=map[string]json.RawMessage{}}
 d.Arguments=args
 arguments,err:=json.Marshal(args);if err!=nil{return "",err}
 raw:=make([]byte,16);if _,err=rand.Read(raw);err!=nil{return "",err}
 eventID:=hex.EncodeToString(raw)
 d.ID=s.Origin+"/interactions/"+eventID
 u,err:=url.Parse(d.Application);if err!=nil||!validResource(d.Application){return "",ErrInvalid}
 audience:="https://"+u.Host
 payload,err:=json.Marshal(map[string]any{"version":"0.1","id":eventID,"origin":s.Origin,"audience":audience,"type":"interaction.created","data":d})
 if err!=nil{return "",err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO command_interactions(id,installation_id,community_id,channel_id,actor_id,command_name,arguments) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb)",d.ID,installation,community,channel,actor,name,string(arguments));err!=nil{return "",err}
 if audience==s.Origin{
  if err=AcceptInteraction(ctx,tx,s.Origin,audience,eventID,payload,d);err!=nil{return "",err}
 }else if err=federation.Enqueue(ctx,tx,s.Origin,eventID,audience,payload);err!=nil{return "",err}
 return d.ID,tx.Commit()
}

func AcceptInteraction(ctx context.Context,tx *sql.Tx,origin,audience,id string,body []byte,d Interaction)error{
 if d.ID!=origin+"/interactions/"+id||!resourceAt(d.Application,audience,"apps")||!resourceAt(d.Installation,origin,"installations")||!resourceAt(d.Community,origin,"communities")||!resourceAt(d.Channel,origin,"channels")||d.Actor==""||d.Epoch==0||!commandName.MatchString(d.Name){return federation.ErrInvalidAction}
 if _,err:=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",d.Installation);err!=nil{return err}
 var rawOptions []byte
 err:=tx.QueryRowContext(ctx,"SELECT c.options FROM application_commands c JOIN applications a ON a.id=c.application_id WHERE c.application_id=$1 AND c.name=$2 AND NOT a.disabled",d.Application,d.Name).Scan(&rawOptions)
 if errors.Is(err,sql.ErrNoRows){return federation.ErrForbidden};if err!=nil{return err}
 options,err:=decodeOptions(rawOptions);if err!=nil{return err}
 if !ValidateArguments(options,d.Arguments){return federation.ErrInvalidAction}
 _,err=tx.ExecContext(ctx,"INSERT INTO bot_events(origin,event_id,application_id,body) SELECT $1,$2,a.id,$4::jsonb FROM applications a JOIN application_commands c ON c.application_id=a.id WHERE a.id=$3 AND NOT a.disabled AND c.name=$6 AND NOT EXISTS(SELECT 1 FROM remote_installation_revocations WHERE installation_id=$5 AND origin=$1 AND application_id=$3) ON CONFLICT DO NOTHING",origin,id,d.Application,string(body),d.Installation,d.Name)
 return err
}
