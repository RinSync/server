package apps

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/base64"
 "errors"
)

type Tokens struct{ DB *sql.DB }

func(t Tokens) Issue(ctx context.Context,owner,app string)(string,error){
 if t.DB==nil||owner==""||app==""{return "",ErrDenied}
 raw:=make([]byte,32)
 if _,err:=rand.Read(raw);err!=nil{return "",err}
 hash:=sha256.Sum256(raw)
 r,err:=t.DB.ExecContext(ctx,"INSERT INTO application_tokens(token_hash,application_id,expires_at) SELECT $1,id,now()+interval '30 days' FROM applications WHERE id=$2 AND owner_id=$3 AND NOT disabled",hash[:],app,owner)
 if err!=nil{return "",err}
 n,err:=r.RowsAffected();if err!=nil{return "",err};if n!=1{return "",ErrDenied}
 return "rsbot_"+base64.RawURLEncoding.EncodeToString(raw),nil
}
func(t Tokens) Authenticate(ctx context.Context,token string)(string,error){
 if t.DB==nil||len(token)!=49||token[:6]!="rsbot_"{return "",ErrDenied}
 raw,err:=base64.RawURLEncoding.Strict().DecodeString(token[6:])
 if err!=nil||len(raw)!=32{return "",ErrDenied}
 hash:=sha256.Sum256(raw)
 var app string
 err=t.DB.QueryRowContext(ctx,"SELECT t.application_id FROM application_tokens t JOIN applications a ON a.id=t.application_id WHERE t.token_hash=$1 AND t.revoked_at IS NULL AND t.expires_at>now() AND NOT a.disabled",hash[:]).Scan(&app)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied}
 return app,err
}
func(t Tokens) RevokeAll(ctx context.Context,owner,app string)error{
 if t.DB==nil{return ErrDenied}
 tx,err:=t.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var id string
 err=tx.QueryRowContext(ctx,"SELECT id FROM applications WHERE id=$1 AND owner_id=$2 FOR UPDATE",app,owner).Scan(&id)
 if errors.Is(err,sql.ErrNoRows){return ErrDenied};if err!=nil{return err}
 _,err=tx.ExecContext(ctx,"UPDATE application_tokens SET revoked_at=now() WHERE application_id=$1 AND revoked_at IS NULL",id)
 if err!=nil{return err};return tx.Commit()
}
