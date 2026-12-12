package federation

import (
 "context"
 "database/sql"
 "errors"
 "time"
)

type Outbox struct { DB *sql.DB; Sender *Sender }

// RunOne serializes delivery of a row using a PostgreSQL transaction lock.
// Network I/O is bounded by Sender's timeout. A crash after remote acceptance
// and before local commit causes an identical retry, not loss.
func(o Outbox) RunOne(ctx context.Context)(bool,error){
 if o.DB==nil||o.Sender==nil{return false,errors.New("outbox not configured")}
 tx,err:=o.DB.BeginTx(ctx,nil)
 if err!=nil{return false,err}
 defer tx.Rollback()
 var origin,id,audience string
 var body []byte
 var attempts int
 err=tx.QueryRowContext(ctx,"SELECT origin,event_id,audience,body,attempts FROM federation_outbox WHERE delivered_at IS NULL AND cancelled_at IS NULL AND failed_at IS NULL AND next_attempt_at<=now() AND origin=$1 ORDER BY next_attempt_at,event_id LIMIT 1 FOR UPDATE SKIP LOCKED",o.Sender.origin).Scan(&origin,&id,&audience,&body,&attempts)
 if errors.Is(err,sql.ErrNoRows){return false,nil}
 if err!=nil{return false,err}
 err=o.Sender.Deliver(ctx,audience,body)
 if err==nil{
  _,err=tx.ExecContext(ctx,"UPDATE federation_outbox SET delivered_at=now() WHERE origin=$1 AND event_id=$2 AND audience=$3",origin,id,audience)
 }else{
  if ctx.Err()!=nil{return false,ctx.Err()}
  var rejection *DeliveryError
  if errors.As(err,&rejection)&&rejection.Permanent(){
   _,err=tx.ExecContext(ctx,"UPDATE federation_outbox SET failed_at=now(),failure_status=$4 WHERE origin=$1 AND event_id=$2 AND audience=$3",origin,id,audience,rejection.Status)
   if err!=nil{return false,err}
   return true,tx.Commit()
  }
  delay:=retryDelay(attempts)
  _,err=tx.ExecContext(ctx,"UPDATE federation_outbox SET attempts=LEAST(attempts::bigint+1,2147483647)::integer,next_attempt_at=now()+($4::bigint * interval '1 second') WHERE origin=$1 AND event_id=$2 AND audience=$3",origin,id,audience,int64(delay/time.Second))
 }
 if err!=nil{return false,err}
 return true,tx.Commit()
}
func retryDelay(attempts int)time.Duration{
 if attempts<0{attempts=0}
 if attempts>10{attempts=10}
 return time.Second*time.Duration(1<<attempts)
}
