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

type ModalField struct {
 CustomID string `json:"custom_id"`
 Label string `json:"label"`
 Style string `json:"style"`
 Required bool `json:"required"`
 MinLength int `json:"min_length,omitempty"`
 MaxLength int `json:"max_length"`
 Placeholder string `json:"placeholder,omitempty"`
}
type Modal struct {
 CustomID string `json:"custom_id"`
 Title string `json:"title"`
 Fields []ModalField `json:"fields"`
}

func ValidateModal(m *Modal)bool{
 if m==nil||!componentText(m.CustomID,100)||!componentText(m.Title,100)||len(m.Fields)<1||len(m.Fields)>5{return false}
 seen:=map[string]bool{}
 for _,f:=range m.Fields{
  if !componentText(f.CustomID,100)||seen[f.CustomID]||!componentText(f.Label,100)||!utf8.ValidString(f.Placeholder)||len(f.Placeholder)>256||strings.ContainsRune(f.Placeholder,0){return false}
  if f.Style!="short"&&f.Style!="paragraph"{return false}
  if f.MinLength<0||f.MaxLength<1||f.MaxLength>4000||f.MinLength>f.MaxLength{return false}
  seen[f.CustomID]=true
 }
 return true
}
func ValidateModalValues(m *Modal,values map[string]string)bool{
 if !ValidateModal(m)||len(values)>len(m.Fields){return false}
 seen:=map[string]bool{}
 for _,f:=range m.Fields{
  seen[f.CustomID]=true
  v,ok:=values[f.CustomID]
  if !ok||v==""{if f.Required{return false};continue}
  if !utf8.ValidString(v)||strings.ContainsRune(v,0)||len(v)<f.MinLength||len(v)>f.MaxLength{return false}
  if f.Style=="short"&&strings.ContainsAny(v,"\r\n"){return false}
 }
 for key:=range values{if !seen[key]{return false}}
 return true
}

// OpenModal is called under the original interaction's exclusive row lock.
func OpenModal(ctx context.Context,tx *sql.Tx,interaction string,m *Modal)error{
 if !ValidateModal(m){return ErrInvalid}
 var exists bool
 if err:=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM interaction_responses WHERE interaction_id=$1)",interaction).Scan(&exists);err!=nil{return err}
 if exists{return ErrConflict}
 raw,err:=json.Marshal(m);if err!=nil{return err}
 r,err:=tx.ExecContext(ctx,"INSERT INTO interaction_modals(interaction_id,definition,expires_at) SELECT id,$2::jsonb,LEAST(now()+interval '5 minutes',created_at+interval '15 minutes') FROM command_interactions WHERE id=$1 ON CONFLICT DO NOTHING",interaction,string(raw))
 if err!=nil{return err};n,err:=r.RowsAffected();if err!=nil{return err};if n!=1{return ErrConflict};return nil
}

func(s Installer) ReadModal(ctx context.Context,actor,id string)(Modal,error){
 var m Modal
 if s.DB==nil||!resourceAt(id,s.Origin,"interactions"){return m,ErrInvalid}
 var raw []byte
 err:=s.DB.QueryRowContext(ctx,"SELECT f.definition FROM interaction_modals f JOIN command_interactions c ON c.id=f.interaction_id JOIN app_installations i ON i.id=c.installation_id JOIN community_members u ON u.community_id=c.community_id AND u.user_id=$2 WHERE f.interaction_id=$1 AND c.actor_id=$2 AND NOT i.revoked AND f.expires_at>now() AND f.submitted_at IS NULL",id,actor).Scan(&raw)
 if errors.Is(err,sql.ErrNoRows){return m,ErrDenied};if err!=nil{return m,err}
 err=json.Unmarshal(raw,&m);return m,err
}

type ModalSubmission struct {
 ID string `json:"interaction_id"`
 Parent string `json:"parent_interaction_id"`
 Application string `json:"application"`
 Installation string `json:"installation_id"`
 Community string `json:"community_id"`
 Channel string `json:"channel_id"`
 Actor string `json:"actor_id"`
 CustomID string `json:"custom_id"`
 Values map[string]string `json:"values"`
 Epoch uint64 `json:"epoch"`
}

func(s Installer) SubmitModal(ctx context.Context,actor,parent string,values map[string]string)(string,error){
 if s.DB==nil||!resourceAt(parent,s.Origin,"interactions"){return "",ErrInvalid}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 d:=ModalSubmission{Parent:parent,Actor:actor,Values:values}
 var raw []byte
 var previous sql.NullString
 err=tx.QueryRowContext(ctx,"SELECT c.installation_id,c.community_id,c.channel_id,i.application,i.epoch,f.definition,f.submission_id FROM interaction_modals f JOIN command_interactions c ON c.id=f.interaction_id JOIN app_installations i ON i.id=c.installation_id JOIN community_members u ON u.community_id=c.community_id AND u.user_id=$2 JOIN app_installation_scopes sc ON sc.installation_id=i.id AND sc.scope='commands.receive' WHERE f.interaction_id=$1 AND c.actor_id=$2 AND NOT i.revoked AND f.expires_at>now() FOR UPDATE OF f FOR SHARE OF i,u",parent,actor).Scan(&d.Installation,&d.Community,&d.Channel,&d.Application,&d.Epoch,&raw,&previous)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 if previous.Valid{return "",ErrConflict}
 var m Modal
 if json.Unmarshal(raw,&m)!=nil||!ValidateModalValues(&m,values){return "",ErrInvalid}
 d.CustomID=m.CustomID
 if values==nil{d.Values=map[string]string{}}
 b:=make([]byte,16);if _,err=rand.Read(b);err!=nil{return "",err}
 id:=hex.EncodeToString(b);d.ID=s.Origin+"/interactions/"+id
 u,err:=url.Parse(d.Application);if err!=nil||!validResource(d.Application){return "",ErrInvalid}
 audience:="https://"+u.Host
 payload,err:=json.Marshal(map[string]any{"version":"0.1","id":id,"origin":s.Origin,"audience":audience,"type":"modal.submitted","data":d});if err!=nil{return "",err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO command_interactions(id,installation_id,community_id,channel_id,actor_id,command_name) VALUES($1,$2,$3,$4,$5,'')",d.ID,d.Installation,d.Community,d.Channel,actor);err!=nil{return "",err}
 if _,err=tx.ExecContext(ctx,"UPDATE interaction_modals SET submission_id=$2,submitted_at=now() WHERE interaction_id=$1",parent,d.ID);err!=nil{return "",err}
 if audience==s.Origin{err=AcceptModalSubmission(ctx,tx,s.Origin,audience,id,payload,d)}else{err=federation.Enqueue(ctx,tx,s.Origin,id,audience,payload)}
 if err!=nil{return "",err};return d.ID,tx.Commit()
}

func AcceptModalSubmission(ctx context.Context,tx *sql.Tx,origin,audience,id string,body []byte,d ModalSubmission)error{
 if d.ID!=origin+"/interactions/"+id||!resourceAt(d.Parent,origin,"interactions")||!resourceAt(d.Application,audience,"apps")||!resourceAt(d.Installation,origin,"installations")||!resourceAt(d.Community,origin,"communities")||!resourceAt(d.Channel,origin,"channels")||d.Actor==""||d.Epoch==0||!componentText(d.CustomID,100)||len(d.Values)>5{return federation.ErrInvalidAction}
 for k,v:=range d.Values{if !componentText(k,100)||!utf8.ValidString(v)||strings.ContainsRune(v,0)||len(v)>4000{return federation.ErrInvalidAction}}
 if _,err:=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",d.Installation);err!=nil{return err}
 _,err:=tx.ExecContext(ctx,"INSERT INTO bot_events(origin,event_id,application_id,body) SELECT $1,$2,a.id,$4::jsonb FROM applications a JOIN application_scopes s ON s.application_id=a.id AND s.scope='commands.receive' WHERE a.id=$3 AND NOT a.disabled AND NOT EXISTS(SELECT 1 FROM remote_installation_revocations WHERE installation_id=$5 AND origin=$1 AND application_id=$3) ON CONFLICT DO NOTHING",origin,id,d.Application,string(body),d.Installation)
 return err
}
