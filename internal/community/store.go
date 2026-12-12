package community

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
 "strings"
 "unicode/utf8"
 "github.com/RinSync/server/internal/apps"
 "github.com/RinSync/server/internal/media"
)

var ErrDenied=errors.New("community action denied")
var ErrInvalid=errors.New("invalid community input")
type Store struct { DB *sql.DB; Origin string }
func validName(s string,max int)bool{
 return utf8.ValidString(s)&&strings.TrimSpace(s)!=""&&utf8.RuneCountInString(s)<=max
}
func(s Store) id(kind string)(string,error){
 if s.DB==nil||!strings.HasPrefix(s.Origin,"https://")||strings.HasSuffix(s.Origin,"/"){return "",ErrInvalid}
 b:=make([]byte,16)
 if _,err:=rand.Read(b);err!=nil{return "",err}
 return s.Origin+"/"+kind+"/"+hex.EncodeToString(b),nil
}

// Create requires an authenticated local user. Owner membership is atomic.
func(s Store) Create(ctx context.Context,owner,name string)(string,error){
 if !validName(name,128)||owner==""{return "",ErrInvalid}
 id,err:=s.id("communities");if err!=nil{return "",err}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"INSERT INTO communities(id,name,owner_id) VALUES($1,$2,$3)",id,name,owner);err!=nil{return "",err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO community_members(community_id,user_id,role) VALUES($1,$2,'owner')",id,owner);err!=nil{return "",err}
 if err=tx.Commit();err!=nil{return "",err}
 return id,nil
}

func(s Store) CreateChannel(ctx context.Context,actor,communityID,name string)(string,error){
 if !validName(name,100){return "",ErrInvalid}
 id,err:=s.id("channels");if err!=nil{return "",err}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 var role string
 err=tx.QueryRowContext(ctx,"SELECT role FROM community_members WHERE community_id=$1 AND user_id=$2 FOR SHARE",communityID,actor).Scan(&role)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 if role!="owner"&&role!="admin"{return "",ErrDenied}
 if _,err=tx.ExecContext(ctx,"INSERT INTO channels(id,community_id,name) VALUES($1,$2,$3)",id,communityID,name);err!=nil{return "",err}
 if err=tx.Commit();err!=nil{return "",err}
 return id,nil
}

func(s Store) SendMessage(ctx context.Context,actor,communityID,channelID,body string)(string,error){
 return s.SendMessageWithAttachments(ctx,actor,communityID,channelID,body,nil)
}
func(s Store) SendMessageWithAttachments(ctx context.Context,actor,communityID,channelID,body string,attachments []string)(string,error){
 if !utf8.ValidString(body)||strings.TrimSpace(body)==""||len(body)>16384{return "",ErrInvalid}
 id,err:=s.id("messages");if err!=nil{return "",err}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 var role string
 err=tx.QueryRowContext(ctx,"SELECT role FROM community_members WHERE community_id=$1 AND user_id=$2 FOR SHARE",communityID,actor).Scan(&role)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 var channel string
 err=tx.QueryRowContext(ctx,"SELECT id FROM channels WHERE id=$1 AND community_id=$2 FOR SHARE",channelID,communityID).Scan(&channel)
 if errors.Is(err,sql.ErrNoRows){return "",ErrDenied};if err!=nil{return "",err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO messages(id,community_id,channel_id,author_id,body) VALUES($1,$2,$3,$4,$5)",id,communityID,channelID,actor,body);err!=nil{return "",err}
 if err=media.Bind(ctx,tx,s.Origin,actor,communityID,id,attachments);err!=nil{
  if errors.Is(err,media.ErrInvalid){return "",ErrInvalid}
  if errors.Is(err,media.ErrDenied){return "",ErrDenied}
  return "",err
 }
 if err=apps.FanoutMessage(ctx,tx,s.Origin,communityID,channelID,id,actor,body);err!=nil{return "",err}
 if err=tx.Commit();err!=nil{return "",err}
 return id,nil
}
