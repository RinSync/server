package apps

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
 "strings"
 "time"
)

type Installer struct {
 DB *sql.DB
 Origin string
 Resolve KeyResolver
}

// Install verifies the manifest and locks the administrator's membership in
// the same transaction that creates the grant. No remote privileges are implied.
func(s Installer) Install(ctx context.Context,actor,community string,signed SignedManifest,scopes []string)(Installation,error){
 if s.DB==nil||actor==""||!strings.HasPrefix(community,s.Origin+"/communities/")||!validResource(community)||len(scopes)==0{return Installation{},ErrInvalid}
 m,err:=VerifyManifest(signed,s.Resolve,time.Now())
 if err!=nil{return Installation{},ErrInvalid}
 offered:=map[string]bool{}
 for _,scope:=range m.Scopes{offered[scope]=true}
 for _,scope:=range scopes{if !offered[scope]{return Installation{},ErrDenied};delete(offered,scope)}
 raw:=make([]byte,16)
 if _,err=rand.Read(raw);err!=nil{return Installation{},err}
 id:=s.Origin+"/installations/"+hex.EncodeToString(raw)
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return Installation{},err};defer tx.Rollback()
 var role string
 err=tx.QueryRowContext(ctx,"SELECT role FROM community_members WHERE community_id=$1 AND user_id=$2 FOR SHARE",community,actor).Scan(&role)
 if errors.Is(err,sql.ErrNoRows){return Installation{},ErrDenied};if err!=nil{return Installation{},err}
 if role!="owner"&&role!="admin"{return Installation{},ErrDenied}
 r,err:=tx.ExecContext(ctx,"INSERT INTO app_installations(id,community,application) VALUES($1,$2,$3) ON CONFLICT DO NOTHING",id,community,m.Application)
 if err!=nil{return Installation{},err}
 n,err:=r.RowsAffected();if err!=nil{return Installation{},err};if n!=1{return Installation{},ErrConflict}
 for _,scope:=range scopes{if _,err=tx.ExecContext(ctx,"INSERT INTO app_installation_scopes(installation_id,scope) VALUES($1,$2)",id,scope);err!=nil{return Installation{},err}}
 for _,scope:=range scopes{
  if scope!="commands.receive"{continue}
  for _,c:=range m.Commands{options,err:=encodeOptions(c.Options);if err!=nil{return Installation{},err};if _,err=tx.ExecContext(ctx,"INSERT INTO installation_commands(installation_id,name,description,options) VALUES($1,$2,$3,$4::jsonb)",id,c.Name,c.Description,options);err!=nil{return Installation{},err}}
 }
 if err=tx.Commit();err!=nil{return Installation{},err}
 return Installation{ID:id,Community:community,Application:m.Application,Epoch:1,Scopes:append([]string(nil),scopes...)},nil
}
