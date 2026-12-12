package media

import (
 "context"
 "database/sql"
 "errors"
 "time"
)

// CollectExpired detaches only expired, unbound uploads. The durable deletion
// queue is committed before any external object is removed.
func(s Store) CollectExpired(ctx context.Context)error{
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 _,err=tx.ExecContext(ctx,`WITH victims AS (
 SELECT id FROM media_uploads WHERE message_id IS NULL AND expires_at<=now()
 ORDER BY expires_at,id LIMIT 100 FOR UPDATE SKIP LOCKED
 ), removed AS (
 DELETE FROM media_uploads a USING victims v WHERE a.id=v.id
 RETURNING a.storage_backend,a.storage_key
 ) INSERT INTO media_gc(storage_backend,storage_key) SELECT storage_backend,storage_key FROM removed WHERE storage_backend IN ('filesystem','s3') ON CONFLICT DO NOTHING`)
 if err!=nil{return err};return tx.Commit()
}

func(s Store) CollectBlob(ctx context.Context)(bool,error){
 if s.Files==nil&&s.Objects==nil{return false,nil}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return false,err};defer tx.Rollback()
 var backend,key string
 err=tx.QueryRowContext(ctx,"SELECT storage_backend,storage_key FROM media_gc ORDER BY queued_at,storage_key LIMIT 1 FOR UPDATE SKIP LOCKED").Scan(&backend,&key)
 if errors.Is(err,sql.ErrNoRows){return false,nil};if err!=nil{return false,err}
 var referenced bool
 if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM media_uploads WHERE storage_backend=$1 AND storage_key=$2)",backend,key).Scan(&referenced);err!=nil{return false,err}
 if referenced{return false,errors.New("queued media object still referenced")}
 target:=s.blobBackend(backend);if target==nil{return false,errors.New("media cleanup backend unavailable")}
 if err=target.Delete(ctx,key);err!=nil{return false,err}
 if _,err=tx.ExecContext(ctx,"DELETE FROM media_gc WHERE storage_backend=$1 AND storage_key=$2",backend,key);err!=nil{return false,err}
 return true,tx.Commit()
}

func(s Store) RunGC(ctx context.Context,report func(error)){
 timer:=time.NewTicker(time.Minute);defer timer.Stop()
 for{
  func(){
   work,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel()
   if err:=s.CollectExpired(work);err!=nil{if ctx.Err()==nil&&report!=nil{report(err)};return}
   for n:=0;n<100;n++{
    ok,err:=s.CollectBlob(work)
    if err!=nil{if ctx.Err()==nil&&report!=nil{report(err)};return}
    if !ok{return}
   }
  }()
  select{case <-ctx.Done():return;case <-timer.C:}
 }
}
