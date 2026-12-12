package federation

import (
 "bytes"
 "context"
 "database/sql"
 "errors"
 "time"
)

var ErrReplay = errors.New("replayed nonce")
var ErrEventConflict = errors.New("event ID reused with different content")

type AcceptedEvent struct {
 Origin, ID, Audience, Nonce string
 ExpiresAt time.Time
 Body []byte
}

type Inbox struct {
 DB *sql.DB
 Project func(context.Context,*sql.Tx,string,string,string,[]byte)error
}

// Accept persists a previously authenticated event and its nonce atomically.
// The caller must verify signature, audience, expiry and body before calling.
// An identical event may be retried with a fresh nonce; conflicting content
// is rejected. No ACK may be sent before Commit succeeds.
func (i Inbox) Accept(ctx context.Context, e AcceptedEvent) (bool,error) {
 if i.DB==nil || e.Origin=="" || e.ID=="" || e.Audience=="" || e.Nonce=="" || !time.Now().Before(e.ExpiresAt) || len(e.Body)==0 || len(e.Body)>1048576 { return false,errors.New("invalid inbox input") }
 tx,err:=i.DB.BeginTx(ctx,nil)
 if err!=nil {return false,err}
 defer tx.Rollback()
 r,err:=tx.ExecContext(ctx,"INSERT INTO federation_nonces(origin,nonce,expires_at) VALUES($1,$2,$3) ON CONFLICT DO NOTHING",e.Origin,e.Nonce,e.ExpiresAt)
 if err!=nil{return false,err}
 n,err:=r.RowsAffected()
 if err!=nil{return false,err}
 if n==0{return false,ErrReplay}
 r,err=tx.ExecContext(ctx,"INSERT INTO federation_inbox(origin,event_id,audience,body) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING",e.Origin,e.ID,e.Audience,e.Body)
 if err!=nil{return false,err}
 n,err=r.RowsAffected()
 if err!=nil{return false,err}
 if n==0 {
  var body []byte
  var audience string
  err=tx.QueryRowContext(ctx,"SELECT audience,body FROM federation_inbox WHERE origin=$1 AND event_id=$2",e.Origin,e.ID).Scan(&audience,&body)
  if err!=nil{return false,err}
  if audience!=e.Audience || !bytes.Equal(body,e.Body){return false,ErrEventConflict}
 }
 if n==1 && i.Project!=nil {if err=i.Project(ctx,tx,e.Origin,e.Audience,e.ID,e.Body);err!=nil{return false,err}}
 if err=tx.Commit();err!=nil{return false,err}
 return n==1,nil
}
