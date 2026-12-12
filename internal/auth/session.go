package auth

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/base64"
 "errors"
 "time"
)

var ErrUnauthorized=errors.New("unauthorized")
type Sessions struct { DB *sql.DB }

// Issue is called only after a user's identity has been authenticated.
func(s Sessions) Issue(ctx context.Context,userID string,ttl time.Duration)(string,error){
 if s.DB==nil||userID==""||ttl<time.Second||ttl>30*24*time.Hour{return "",ErrUnauthorized}
 raw:=make([]byte,32)
 if _,err:=rand.Read(raw);err!=nil{return "",err}
 token:=base64.RawURLEncoding.EncodeToString(raw)
 hash:=sha256.Sum256(raw)
 _,err:=s.DB.ExecContext(ctx,"INSERT INTO user_sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+($3::bigint * interval '1 second'))",hash[:],userID,int64(ttl/time.Second))
 if err!=nil{return "",err}
 return token,nil
}

func digest(token string)([32]byte,error){
 if len(token)!=43{return [32]byte{},ErrUnauthorized}
 raw,err:=base64.RawURLEncoding.Strict().DecodeString(token)
 if err!=nil||len(raw)!=32{return [32]byte{},ErrUnauthorized}
 return sha256.Sum256(raw),nil
}

func(s Sessions) Authenticate(ctx context.Context,token string)(string,error){
 hash,err:=digest(token)
 if err!=nil||s.DB==nil{return "",ErrUnauthorized}
 var user string
 err=s.DB.QueryRowContext(ctx,"SELECT user_id FROM user_sessions WHERE token_hash=$1 AND revoked_at IS NULL AND expires_at>now()",hash[:]).Scan(&user)
 if errors.Is(err,sql.ErrNoRows){return "",ErrUnauthorized}
 if err!=nil{return "",err}
 return user,nil
}

func(s Sessions) Revoke(ctx context.Context,token string)error{
 hash,err:=digest(token)
 if err!=nil||s.DB==nil{return ErrUnauthorized}
 _,err=s.DB.ExecContext(ctx,"UPDATE user_sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL",hash[:])
 return err
}
