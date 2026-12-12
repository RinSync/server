package community

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/base64"
 "errors"
)

func inviteHash(token string)([32]byte,error){
 if len(token)!=43{return [32]byte{},ErrInvalid}
 raw,err:=base64.RawURLEncoding.Strict().DecodeString(token)
 if err!=nil||len(raw)!=32{return [32]byte{},ErrInvalid}
 return sha256.Sum256(raw),nil
}

// CreateInvite issues a bounded bearer capability after checking local roles.
func(s Store) CreateInvite(ctx context.Context,actor,community string,uses,ttlSeconds int)(string,error){
 if s.DB==nil||uses<1||uses>100||ttlSeconds<60||ttlSeconds>604800{return "",ErrInvalid}
 raw:=make([]byte,32);if _,err:=rand.Read(raw);err!=nil{return "",err}
 hash:=sha256.Sum256(raw)
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 var role string
 err=tx.QueryRowContext(ctx,"SELECT role FROM community_members WHERE community_id=$1 AND user_id=$2 FOR SHARE",community,actor).Scan(&role)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 if role!="owner"&&role!="admin"{return "",ErrDenied}
 _,err=tx.ExecContext(ctx,"INSERT INTO community_invites(token_hash,community_id,created_by,expires_at,remaining) VALUES($1,$2,$3,now()+($4::integer * interval '1 second'),$5)",hash[:],community,actor,ttlSeconds,uses)
 if err!=nil{return "",err};if err=tx.Commit();err!=nil{return "",err}
 return base64.RawURLEncoding.EncodeToString(raw),nil
}

// JoinInvite consumes one use only when a new local membership is inserted.
// Remote actor authentication requires a separate federation flow.
func(s Store) JoinInvite(ctx context.Context,actor,token string)(string,error){
 hash,err:=inviteHash(token);if err!=nil||s.DB==nil||actor==""{return "",ErrDenied}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 var community string
 err=tx.QueryRowContext(ctx,"SELECT community_id FROM community_invites WHERE token_hash=$1 AND NOT revoked AND expires_at>now() AND remaining>0 FOR UPDATE",hash[:]).Scan(&community)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 var local bool
 if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM local_users WHERE id=$1)",actor).Scan(&local);err!=nil{return "",err}
 if !local{return "",ErrDenied}
 r,err:=tx.ExecContext(ctx,"INSERT INTO community_members(community_id,user_id,role) VALUES($1,$2,'member') ON CONFLICT DO NOTHING",community,actor)
 if err!=nil{return "",err};n,err:=r.RowsAffected();if err!=nil{return "",err}
 if n==1{if _,err=tx.ExecContext(ctx,"UPDATE community_invites SET remaining=remaining-1 WHERE token_hash=$1",hash[:]);err!=nil{return "",err}}
 if err=tx.Commit();err!=nil{return "",err};return community,nil
}
