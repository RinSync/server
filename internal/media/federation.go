package media

import (
 "context"
 "database/sql"
 "encoding/hex"
 "errors"
 "strings"
 "time"
)

type FetchRequest struct {
 AttachmentID string `json:"attachment_id"`
 MessageID string `json:"message_id"`
 Application string `json:"application"`
 Installation string `json:"installation_id"`
 Epoch uint64 `json:"epoch"`
}

func validFetchResource(id,origin,kind string)bool{
 prefix:=origin+"/"+kind+"/"
 return len(id)<=1024&&strings.HasPrefix(id,prefix)&&len(id)>len(prefix)&&!strings.ContainsAny(id,"?#%\\\r\n")
}

// FetchBot checks the authoritative grant on every request. A peer's identity
// authenticates only applications belonging to that peer, not all applications.
func(s Store) FetchBot(ctx context.Context,peer string,q FetchRequest)(Attachment,[]byte,error){
 var out Attachment
 if s.DB==nil||!validID(q.AttachmentID,s.Origin)||!validFetchResource(q.MessageID,s.Origin,"messages")||!validFetchResource(q.Installation,s.Origin,"installations")||!validFetchResource(q.Application,peer,"apps")||q.Epoch==0||q.Epoch>9223372036854775807{return out,nil,ErrInvalid}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return out,nil,err};defer tx.Rollback()
 var data,hash []byte
 var backend string
 var key sql.NullString
 err=tx.QueryRowContext(ctx,"SELECT a.id,a.filename,a.content_type,a.sha256,a.content,a.size_bytes,a.storage_backend,a.storage_key FROM media_uploads a JOIN messages m ON m.id=a.message_id AND m.community_id=a.community_id JOIN app_installations i ON i.community=m.community_id JOIN app_installation_scopes sc ON sc.installation_id=i.id AND sc.scope='messages.read' WHERE a.id=$1 AND m.id=$2 AND i.id=$3 AND i.application=$4 AND i.epoch=$5 AND NOT i.revoked AND m.deleted_at IS NULL FOR SHARE OF a,m,i",q.AttachmentID,q.MessageID,q.Installation,q.Application,q.Epoch).Scan(&out.ID,&out.Filename,&out.ContentType,&hash,&data,&out.Size,&backend,&key)
 if errors.Is(err,sql.ErrNoRows){return out,nil,ErrDenied};if err!=nil{return out,nil,err}
 out.SHA256=hex.EncodeToString(hash)
 switch backend{
 case "postgres":
 case "filesystem","s3":
  target:=s.blobBackend(backend)
  if target==nil||!key.Valid{return out,nil,errors.New("media backend unavailable")}
  data,err=target.Get(ctx,key.String,out.Size);if err!=nil{return out,nil,err}
 default:return out,nil,errors.New("unknown media backend")
 }
 if !verifyBlob(data,out.Size,out.SHA256){return out,nil,errors.New("media integrity mismatch")}
 if err=tx.Commit();err!=nil{return out,nil,err}
 return out,data,nil
}

// ClaimNonce commits replay protection independently of the fetch outcome.
func(s Store) ClaimNonce(ctx context.Context,origin,nonce string,expiry time.Time)(bool,error){
 if s.DB==nil||origin==""||nonce==""||!time.Now().Before(expiry){return false,ErrInvalid}
 r,err:=s.DB.ExecContext(ctx,"INSERT INTO federation_nonces(origin,nonce,expires_at) VALUES($1,$2,$3) ON CONFLICT DO NOTHING",origin,nonce,expiry)
 if err!=nil{return false,err};n,err:=r.RowsAffected();return n==1,err
}
