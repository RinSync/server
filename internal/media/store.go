package media

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "errors"
 "net/http"
 "strings"
 "unicode"
 "unicode/utf8"
)

const MaxBytes=8*1024*1024
const MaxAttachments=10
var ErrInvalid=errors.New("invalid attachment")
var ErrDenied=errors.New("attachment access denied")
var ErrQuota=errors.New("attachment quota exceeded")
type Store struct{DB *sql.DB;Origin string; Files *Filesystem; Objects *S3; WriteBackend string}
type Attachment struct {
 ID string `json:"id"`
 Filename string `json:"filename"`
 ContentType string `json:"content_type"`
 Size int64 `json:"size"`
 SHA256 string `json:"sha256"`
}

func validFilename(s string)bool{
 if !utf8.ValidString(s)||len(s)==0||len(s)>255||strings.TrimSpace(s)==""||s=="."||s==".."||strings.ContainsAny(s,"/\\"){return false}
 for _,r:=range s{if unicode.IsControl(r)||unicode.Is(unicode.Cf,r){return false}}
 return true
}
func validID(id,origin string)bool{
 prefix:=origin+"/attachments/"
 if !strings.HasPrefix(id,prefix){return false}
 suffix:=strings.TrimPrefix(id,prefix)
 b,err:=hex.DecodeString(suffix)
 return err==nil&&len(b)==16&&suffix==strings.ToLower(suffix)
}

func(s Store) Upload(ctx context.Context,actor,community,filename string,content []byte)(Attachment,error){
 var out Attachment
 if s.DB==nil||actor==""||!validFilename(filename)||len(content)==0||len(content)>MaxBytes{return out,ErrInvalid}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return out,err};defer tx.Rollback()
 var member string
 err=tx.QueryRowContext(ctx,"SELECT user_id FROM community_members WHERE community_id=$1 AND user_id=$2 FOR SHARE",community,actor).Scan(&member)
 if errors.Is(err,sql.ErrNoRows){return out,ErrDenied};if err!=nil{return out,err}
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))","media:"+actor);err!=nil{return out,err}
 if _,err=tx.ExecContext(ctx,"DELETE FROM media_uploads WHERE owner_id=$1 AND message_id IS NULL AND expires_at<=now() AND storage_backend='postgres'",actor);err!=nil{return out,err}
 var total int64
 if err=tx.QueryRowContext(ctx,"SELECT COALESCE(sum(size_bytes),0) FROM media_uploads WHERE owner_id=$1",actor).Scan(&total);err!=nil{return out,err}
 if total+int64(len(content))>256*1024*1024{return out,ErrQuota}
 b:=make([]byte,16);if _,err=rand.Read(b);err!=nil{return out,err}
 hash:=sha256.Sum256(content)
 out=Attachment{ID:s.Origin+"/attachments/"+hex.EncodeToString(b),Filename:filename,ContentType:http.DetectContentType(content),Size:int64(len(content)),SHA256:hex.EncodeToString(hash[:])}
 backend:=s.WriteBackend
 if backend==""{if s.Files!=nil{backend="filesystem"}else{backend="postgres"}}
 if backend=="postgres"{
  _,err=tx.ExecContext(ctx,"INSERT INTO media_uploads(id,owner_id,community_id,filename,content_type,sha256,content,size_bytes) VALUES($1,$2,$3,$4,$5,$6,$7,$8)",out.ID,actor,community,filename,out.ContentType,hash[:],content,out.Size)
  if err!=nil{return Attachment{},err};return out,tx.Commit()
 }
 key:=hex.EncodeToString(b)
 // Do not delete published objects on uncertain SQL commits.
 target:=s.blobBackend(backend)
 if target==nil{return Attachment{},errors.New("configured media backend unavailable")}
 if err=target.Put(ctx,key,content);err!=nil{return Attachment{},err}
 _,err=tx.ExecContext(ctx,"INSERT INTO media_uploads(id,owner_id,community_id,filename,content_type,sha256,size_bytes,storage_backend,storage_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)",out.ID,actor,community,filename,out.ContentType,hash[:],out.Size,backend,key)
 if err!=nil{return Attachment{},err}
 return out,tx.Commit()
}

// Bind consumes uploads in the message creation transaction. An upload cannot
// be attached by another user, in another community, or more than once.
func Bind(ctx context.Context,tx *sql.Tx,origin,actor,community,message string,ids []string)error{
 if len(ids)>MaxAttachments{return ErrInvalid}
 seen:=map[string]bool{}
 for _,id:=range ids{
  if !validID(id,origin)||seen[id]{return ErrInvalid};seen[id]=true
  r,err:=tx.ExecContext(ctx,"UPDATE media_uploads SET message_id=$4 WHERE id=$1 AND owner_id=$2 AND community_id=$3 AND message_id IS NULL AND expires_at>now()",id,actor,community,message)
  if err!=nil{return err};n,err:=r.RowsAffected();if err!=nil{return err};if n!=1{return ErrDenied}
 }
 return nil
}

func(s Store) Download(ctx context.Context,actor,id string)(Attachment,[]byte,error){
 var out Attachment
 if s.DB==nil||actor==""||!validID(id,s.Origin){return out,nil,ErrInvalid}
 var data,hash []byte
 var backend string
 var key sql.NullString
 err:=s.DB.QueryRowContext(ctx,"SELECT a.id,a.filename,a.content_type,a.sha256,a.content,a.size_bytes,a.storage_backend,a.storage_key FROM media_uploads a JOIN community_members u ON u.community_id=a.community_id AND u.user_id=$2 LEFT JOIN messages m ON m.id=a.message_id WHERE a.id=$1 AND ((a.message_id IS NULL AND a.owner_id=$2 AND a.expires_at>now()) OR (m.id IS NOT NULL AND m.deleted_at IS NULL AND m.community_id=a.community_id))",id,actor).Scan(&out.ID,&out.Filename,&out.ContentType,&hash,&data,&out.Size,&backend,&key)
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
 return out,data,nil
}

func(s Store) blobBackend(name string)BlobBackend{
 switch name{case "filesystem":if s.Files!=nil{return s.Files};case "s3":if s.Objects!=nil{return s.Objects}}
 return nil
}
