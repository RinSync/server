package media

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "io"
 "os"
 "path/filepath"
 "regexp"
)

// BlobBackend stores immutable objects. Metadata and authorization remain in SQL.
// The root directory must be private to the service, never served directly.
type BlobBackend interface {
 Put(context.Context,string,[]byte)error
 Get(context.Context,string,int64)([]byte,error)
 Delete(context.Context,string)error
}

type Filesystem struct{root string}
var keyPattern=regexp.MustCompile("^[a-f0-9]{32}$")

func NewFilesystem(root string)(*Filesystem,error){
 if root==""||!filepath.IsAbs(root){return nil,errors.New("absolute media directory required")}
 root=filepath.Clean(root)
 if err:=os.MkdirAll(root,0700);err!=nil{return nil,err}
 info,err:=os.Lstat(root)
 if err!=nil{return nil,err}
 if !info.IsDir()||info.Mode().Perm()&0077!=0{return nil,errors.New("media directory must be private")}
 resolved,err:=filepath.EvalSymlinks(root);if err!=nil{return nil,err}
 if resolved!=root{return nil,errors.New("symlinked media root not allowed")}
 return &Filesystem{root:root},nil
}

func(f *Filesystem) path(key string)(string,error){
 if f==nil||!keyPattern.MatchString(key){return "",ErrInvalid}
 return filepath.Join(f.root,key),nil
}

func(f *Filesystem) Put(ctx context.Context,key string,data []byte)error{
 if err:=ctx.Err();err!=nil{return err}
 if len(data)==0||len(data)>MaxBytes{return ErrInvalid}
 path,err:=f.path(key);if err!=nil{return err}
 tmp,err:=os.CreateTemp(f.root,".upload-");if err!=nil{return err}
 defer os.Remove(tmp.Name())
 if _,err=tmp.Write(data);err!=nil{tmp.Close();return err}
 if err=tmp.Sync();err!=nil{tmp.Close();return err}
 if err=tmp.Close();err!=nil{return err}
 if err=ctx.Err();err!=nil{return err}
 // Link atomically publishes a complete object without replacing an existing key.
 if err=os.Link(tmp.Name(),path);err!=nil{return err}
 dir,err:=os.Open(f.root);if err!=nil{return err};defer dir.Close()
 return dir.Sync()
}

func(f *Filesystem) Get(ctx context.Context,key string,size int64)([]byte,error){
 if err:=ctx.Err();err!=nil{return nil,err}
 if size<1||size>MaxBytes{return nil,ErrInvalid}
 path,err:=f.path(key);if err!=nil{return nil,err}
 info,err:=os.Lstat(path);if err!=nil{return nil,err}
 if !info.Mode().IsRegular()||info.Size()!=size{return nil,errors.New("invalid stored object")}
 file,err:=os.Open(path);if err!=nil{return nil,err};defer file.Close()
 opened,err:=file.Stat();if err!=nil{return nil,err}
 if !os.SameFile(info,opened)||!opened.Mode().IsRegular(){return nil,errors.New("object replaced")}
 data,err:=io.ReadAll(io.LimitReader(file,size+1));if err!=nil{return nil,err}
 if int64(len(data))!=size{return nil,errors.New("object size mismatch")}
 if err=ctx.Err();err!=nil{return nil,err};return data,nil
}

func(f *Filesystem) Delete(ctx context.Context,key string)error{
 if err:=ctx.Err();err!=nil{return err}
 path,err:=f.path(key);if err!=nil{return err}
 err=os.Remove(path);if errors.Is(err,os.ErrNotExist){return nil};return err
}

func verifyBlob(data []byte,size int64,hash string)bool{
 sum:=sha256.Sum256(data)
 return int64(len(data))==size&&hex.EncodeToString(sum[:])==hash
}
