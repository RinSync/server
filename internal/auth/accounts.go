package auth

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
 "regexp"
 "strings"
 "unicode/utf8"

 "golang.org/x/crypto/bcrypt"
)

var ErrInvalidAccount=errors.New("invalid account")
var ErrUsernameTaken=errors.New("username unavailable")
var usernamePattern=regexp.MustCompile("^[a-z0-9_]{3,32}$")

type Accounts struct { DB *sql.DB; Origin string }

func(a Accounts) Register(ctx context.Context,username,display,password string)(string,error){
 if a.DB==nil||!usernamePattern.MatchString(username)||!utf8.ValidString(display)||strings.TrimSpace(display)==""||utf8.RuneCountInString(display)>128||len(password)<12||len(password)>72{return "",ErrInvalidAccount}
 hash,err:=bcrypt.GenerateFromPassword([]byte(password),12)
 if err!=nil{return "",err}
 raw:=make([]byte,16)
 if _,err=rand.Read(raw);err!=nil{return "",err}
 id:=a.Origin+"/users/"+hex.EncodeToString(raw)
 tx,err:=a.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"INSERT INTO local_users(id,display_name) VALUES($1,$2)",id,display);err!=nil{return "",err}
 r,err:=tx.ExecContext(ctx,"INSERT INTO user_credentials(username,user_id,password_hash) VALUES($1,$2,$3) ON CONFLICT(username) DO NOTHING",username,id,string(hash))
 if err!=nil{return "",err}
 n,err:=r.RowsAffected();if err!=nil{return "",err};if n!=1{return "",ErrUsernameTaken}
 if err=tx.Commit();err!=nil{return "",err};return id,nil
}

func(a Accounts) Login(ctx context.Context,username,password string)(string,error){
 if a.DB==nil||!usernamePattern.MatchString(username)||len(password)>72||len(password)==0{return "",ErrUnauthorized}
 var id,hash string
 err:=a.DB.QueryRowContext(ctx,"SELECT user_id,password_hash FROM user_credentials WHERE username=$1",username).Scan(&id,&hash)
 if errors.Is(err,sql.ErrNoRows){
 // Perform comparable work for unknown accounts.
 _,_ = bcrypt.GenerateFromPassword([]byte(password),12)
 return "",ErrUnauthorized
 }
 if err!=nil{return "",err}
 if bcrypt.CompareHashAndPassword([]byte(hash),[]byte(password))!=nil{return "",ErrUnauthorized}
 return id,nil
}
