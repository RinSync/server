package apps

import (
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "database/sql"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "strings"
 "time"
 "unicode/utf8"
)

type Registry struct {
 DB *sql.DB
 Origin, KeyID string
 Key ed25519.PrivateKey
}

func(r Registry) Register(ctx context.Context,owner,name string,scopes []string)(string,error){
 if r.DB==nil||owner==""||!utf8.ValidString(name)||strings.TrimSpace(name)==""||len(name)>128||len(scopes)==0{return "",ErrInvalid}
 seen:=map[string]bool{}
 for _,scope:=range scopes{if !validScope(scope)||seen[scope]{return "",ErrInvalid};seen[scope]=true}
 raw:=make([]byte,16);if _,err:=rand.Read(raw);err!=nil{return "",err}
 id:=r.Origin+"/apps/"+hex.EncodeToString(raw)
 if !validResource(id){return "",ErrInvalid}
 tx,err:=r.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"INSERT INTO applications(id,owner_id,name) VALUES($1,$2,$3)",id,owner,name);err!=nil{return "",err}
 for _,scope:=range scopes{if _,err=tx.ExecContext(ctx,"INSERT INTO application_scopes(application_id,scope) VALUES($1,$2)",id,scope);err!=nil{return "",err}}
 if err=tx.Commit();err!=nil{return "",err};return id,nil
}

func(r Registry) Manifest(ctx context.Context,id string,now time.Time)(SignedManifest,error){
 if r.DB==nil||!strings.HasPrefix(id,r.Origin+"/apps/")||len(r.Key)!=ed25519.PrivateKeySize||r.KeyID==""{return SignedManifest{},ErrInvalid}
 tx,err:=r.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelRepeatableRead,ReadOnly:true})
 if err!=nil{return SignedManifest{},err};defer tx.Rollback()
 m:=Manifest{Version:"0.1",Application:id,Origin:r.Origin,Expires:now.Add(time.Hour).Unix()}
 err=tx.QueryRowContext(ctx,"SELECT name FROM applications WHERE id=$1 AND NOT disabled",id).Scan(&m.Name)
 if errors.Is(err,sql.ErrNoRows){return SignedManifest{},ErrDenied};if err!=nil{return SignedManifest{},err}
 rows,err:=tx.QueryContext(ctx,"SELECT scope FROM application_scopes WHERE application_id=$1 ORDER BY scope",id)
 if err!=nil{return SignedManifest{},err}
 defer rows.Close()
 for rows.Next(){var scope string;if err=rows.Scan(&scope);err!=nil{return SignedManifest{},err};m.Scopes=append(m.Scopes,scope)}
 if err=rows.Err();err!=nil{return SignedManifest{},err};rows.Close()
 commands,err:=tx.QueryContext(ctx,"SELECT name,description,options FROM application_commands WHERE application_id=$1 ORDER BY name",id)
 if err!=nil{return SignedManifest{},err}
 defer commands.Close()
 for commands.Next(){var c Command;var raw []byte;if err=commands.Scan(&c.Name,&c.Description,&raw);err!=nil{return SignedManifest{},err};c.Options,err=decodeOptions(raw);if err!=nil{return SignedManifest{},err};m.Commands=append(m.Commands,c)}
 if err=commands.Err();err!=nil{return SignedManifest{},err};commands.Close()
 if err=tx.Commit();err!=nil{return SignedManifest{},err}
 body,err:=json.Marshal(m);if err!=nil{return SignedManifest{},err}
 sig:=ed25519.Sign(r.Key,append([]byte("RinSync-Manifest-v0.1\n"),body...))
 return SignedManifest{Payload:base64.StdEncoding.EncodeToString(body),KeyID:r.KeyID,Signature:base64.StdEncoding.EncodeToString(sig)},nil
}
