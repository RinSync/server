package media

import (
 "bytes"
 "context"
 "crypto/hmac"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "strings"
 "time"
)

// S3 is a bounded, path-style HTTPS object backend using Signature Version 4.
// The endpoint and credentials are operator configuration, not request input.
type S3 struct {
 endpoint,bucket,region,access,secret,token string
 client *http.Client
}

var bucketPattern=regexp.MustCompile("^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$")
var regionPattern=regexp.MustCompile("^[a-z0-9-]{1,64}$")
var accessPattern=regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")

func NewS3(endpoint,bucket,region,access,secret,token string)(*S3,error){
 u,err:=url.Parse(endpoint)
 if err!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.Path!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||!bucketPattern.MatchString(bucket)||!regionPattern.MatchString(region)||!accessPattern.MatchString(access)||secret==""||strings.ContainsAny(token,"\r\n\t "){return nil,errors.New("invalid S3 configuration")}
 tr:=http.DefaultTransport.(*http.Transport).Clone()
 tr.Proxy=nil
 return &S3{endpoint:endpoint,bucket:bucket,region:region,access:access,secret:secret,token:token,client:&http.Client{Transport:tr,Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}

func shaHex(b []byte)string{h:=sha256.Sum256(b);return hex.EncodeToString(h[:])}
func mac(key []byte,s string)[]byte{h:=hmac.New(sha256.New,key);h.Write([]byte(s));return h.Sum(nil)}

func(s *S3) sign(req *http.Request,data []byte,now time.Time){
 now=now.UTC()
 stamp,day:=now.Format("20060102T150405Z"),now.Format("20060102")
 hash:=shaHex(data)
 req.Header.Set("X-Amz-Date",stamp)
 req.Header.Set("X-Amz-Content-Sha256",hash)
 canonical:="host:"+req.URL.Host+"\nx-amz-content-sha256:"+hash+"\nx-amz-date:"+stamp+"\n"
 signed:="host;x-amz-content-sha256;x-amz-date"
 if s.token!=""{
  req.Header.Set("X-Amz-Security-Token",s.token)
  canonical+="x-amz-security-token:"+s.token+"\n"
  signed+=";x-amz-security-token"
 }
 if req.Method==http.MethodPut{
  req.Header.Set("If-None-Match","*")
  canonical="if-none-match:*\n"+canonical
  // Canonical header names must be lexicographically sorted.
  canonical="host:"+req.URL.Host+"\nif-none-match:*\nx-amz-content-sha256:"+hash+"\nx-amz-date:"+stamp+"\n"
  signed="host;if-none-match;x-amz-content-sha256;x-amz-date"
  if s.token!=""{canonical+="x-amz-security-token:"+s.token+"\n";signed+=";x-amz-security-token"}
 }
 request:=req.Method+"\n"+req.URL.EscapedPath()+"\n\n"+canonical+"\n"+signed+"\n"+hash
 scope:=day+"/"+s.region+"/s3/aws4_request"
 toSign:="AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+shaHex([]byte(request))
 key:=mac(mac(mac(mac([]byte("AWS4"+s.secret),day),s.region),"s3"),"aws4_request")
 req.Header.Set("Authorization","AWS4-HMAC-SHA256 Credential="+s.access+"/"+scope+", SignedHeaders="+signed+", Signature="+hex.EncodeToString(mac(key,toSign)))
}

func(s *S3) request(ctx context.Context,method,key string,data []byte)(*http.Response,error){
 if s==nil||!keyPattern.MatchString(key){return nil,ErrInvalid}
 req,err:=http.NewRequestWithContext(ctx,method,s.endpoint+"/"+s.bucket+"/"+key,bytes.NewReader(data))
 if err!=nil{return nil,err}
 s.sign(req,data,time.Now())
 return s.client.Do(req)
}
func(s *S3) Put(ctx context.Context,key string,data []byte)error{
 if len(data)==0||len(data)>MaxBytes{return ErrInvalid}
 res,err:=s.request(ctx,http.MethodPut,key,data);if err!=nil{return err};defer res.Body.Close()
 if res.StatusCode!=200&&res.StatusCode!=201{return errors.New("S3 object write rejected")}
 return nil
}
func(s *S3) Get(ctx context.Context,key string,size int64)([]byte,error){
 if size<1||size>MaxBytes{return nil,ErrInvalid}
 res,err:=s.request(ctx,http.MethodGet,key,nil);if err!=nil{return nil,err};defer res.Body.Close()
 if res.StatusCode!=200{return nil,errors.New("S3 object read rejected")}
 data,err:=io.ReadAll(io.LimitReader(res.Body,size+1));if err!=nil{return nil,err}
 if int64(len(data))!=size{return nil,errors.New("S3 object size mismatch")}
 return data,nil
}
func(s *S3) Delete(ctx context.Context,key string)error{
 res,err:=s.request(ctx,http.MethodDelete,key,nil);if err!=nil{return err};defer res.Body.Close()
 if res.StatusCode!=204&&res.StatusCode!=200&&res.StatusCode!=404{return errors.New("S3 object deletion rejected")}
 return nil
}

var _ BlobBackend=(*S3)(nil)
