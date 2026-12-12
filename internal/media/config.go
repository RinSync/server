package media

import (
 "context"
 "database/sql"
 "errors"
)

// Configure keeps old storage backends readable while choosing exactly one
// backend for new uploads. Secrets are never included in returned errors.
func Configure(ctx context.Context,db *sql.DB,origin string,getenv func(string)string)(Store,error){
 s:=Store{DB:db,Origin:origin}
 if db==nil||getenv==nil{return s,ErrInvalid}
 var err error
 if root:=getenv("RINSYNC_MEDIA_DIRECTORY");root!=""{
  s.Files,err=NewFilesystem(root)
  if err!=nil{return s,errors.New("invalid private media directory")}
 }
 endpoint,bucket,region:=getenv("RINSYNC_S3_ENDPOINT"),getenv("RINSYNC_S3_BUCKET"),getenv("RINSYNC_S3_REGION")
 access,secret,token:=getenv("RINSYNC_S3_ACCESS_KEY"),getenv("RINSYNC_S3_SECRET_KEY"),getenv("RINSYNC_S3_SESSION_TOKEN")
 if endpoint!=""||bucket!=""||region!=""||access!=""||secret!=""||token!=""{
  s.Objects,err=NewS3(endpoint,bucket,region,access,secret,token)
  if err!=nil{return s,errors.New("invalid S3 media configuration")}
 }
 s.WriteBackend=getenv("RINSYNC_MEDIA_BACKEND")
 if s.WriteBackend==""{
  if s.Objects!=nil&&s.Files!=nil{return s,errors.New("explicit media backend required when both external backends are configured")}
  switch{case s.Objects!=nil:s.WriteBackend="s3";case s.Files!=nil:s.WriteBackend="filesystem";default:s.WriteBackend="postgres"}
 }
 if s.WriteBackend!="postgres"&&s.blobBackend(s.WriteBackend)==nil{return s,errors.New("selected media backend unavailable")}
 rows,err:=db.QueryContext(ctx,"SELECT DISTINCT storage_backend FROM media_uploads UNION SELECT DISTINCT storage_backend FROM media_gc")
 if err!=nil{return s,errors.New("media storage metadata unavailable")};defer rows.Close()
 for rows.Next(){
  var backend string
  if err=rows.Scan(&backend);err!=nil{return s,errors.New("invalid media storage metadata")}
  if backend!="postgres"&&s.blobBackend(backend)==nil{return s,errors.New("existing media requires an unconfigured storage backend")}
 }
 if err=rows.Err();err!=nil{return s,errors.New("media storage metadata unavailable")}
 return s,nil
}
