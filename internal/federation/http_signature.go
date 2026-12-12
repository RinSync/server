package federation

import (
 "bytes"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "fmt"
 "net/http"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"
)

const covered = `("@method" "@target-uri" "content-digest" "rinsync-origin" "rinsync-audience")`
var paramsPattern=regexp.MustCompile(`^sig1=\("@method" "@target-uri" "content-digest" "rinsync-origin" "rinsync-audience"\);created=([0-9]{1,12});expires=([0-9]{1,12});nonce="([A-Za-z0-9_-]{22})";keyid="([A-Za-z0-9._-]{1,128})";alg="ed25519"$`)
var keyPattern=regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
var originPattern=regexp.MustCompile(`^https://[a-z0-9.-]+(:[0-9]{1,5})?$`)

func validOrigin(s string)bool{
 if !originPattern.MatchString(s){return false}
 u,e:=url.Parse(s)
 if e!=nil||u.Hostname()==""||u.Port()=="443"{return false}
 if p:=u.Port();p!=""{n,e:=strconv.Atoi(p);if e!=nil||n<1||n>65535||strconv.Itoa(n)!=p{return false}}
 for _,label:=range strings.Split(u.Hostname(),"."){if label==""||len(label)>63||strings.HasPrefix(label,"-")||strings.HasSuffix(label,"-"){return false}}
 return len(u.Hostname())<=253
}
func one(h http.Header,k string)(string,bool){
 v:=h.Values(k)
 if len(v)!=1||v[0]==""||strings.ContainsAny(v[0],"\r\n"){return "",false}
 return v[0],true
}
func signatureBase(target,digest,origin,audience,params string)[]byte{
 return []byte(fmt.Sprintf("\"@method\": POST\n\"@target-uri\": %s\n\"content-digest\": %s\n\"rinsync-origin\": %s\n\"rinsync-audience\": %s\n\"@signature-params\": %s",target,digest,origin,audience,params))
}

// SignRequest signs the restricted RinSync inbox profile. The request body
// must contain exactly body; the caller must use HTTPS and forbid redirects.
func SignRequest(r *http.Request,body []byte,origin,audience,keyID string,key ed25519.PrivateKey,now time.Time)error{
 return signAt(r,body,origin,audience,keyID,key,now,InboxPath)
}
const MediaFetchPath="/federation/v1/media/fetch"
func SignMediaRequest(r *http.Request,body []byte,origin,audience,keyID string,key ed25519.PrivateKey,now time.Time)error{
 return signAt(r,body,origin,audience,keyID,key,now,MediaFetchPath)
}
func signAt(r *http.Request,body []byte,origin,audience,keyID string,key ed25519.PrivateKey,now time.Time,path string)error{
 if r==nil||r.URL==nil||r.Method!="POST"||!validOrigin(origin)||!validOrigin(audience)||r.URL.String()!=audience+path||r.URL.User!=nil||r.Host!=""&&r.Host!=r.URL.Host||!keyPattern.MatchString(keyID)||len(key)!=ed25519.PrivateKeySize||len(body)==0||len(body)>1048576||now.Unix()<0{return ErrInvalidSignature}
 nonce:=make([]byte,16);if _,e:=rand.Read(nonce);e!=nil{return e}
 n:=base64.RawURLEncoding.EncodeToString(nonce)
 params:=fmt.Sprintf("%s;created=%d;expires=%d;nonce=\"%s\";keyid=\"%s\";alg=\"ed25519\"",covered,now.Unix(),now.Add(2*time.Minute).Unix(),n,keyID)
 sum:=sha256.Sum256(body)
 digest:="sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":"
 sig:=ed25519.Sign(key,signatureBase(audience+path,digest,origin,audience,params))
 if r.Header==nil{r.Header=make(http.Header)}
 r.Header.Set("Content-Digest",digest)
 r.Header.Set("Rinsync-Origin",origin)
 r.Header.Set("Rinsync-Audience",audience)
 r.Header.Set("Signature-Input","sig1="+params)
 r.Header.Set("Signature","sig1=:"+base64.StdEncoding.EncodeToString(sig)+":")
 return nil
}

// HTTPVerifier implements only the fixed signature profile, using an immutable
// operator-provisioned peer-key resolver. HTTPS termination must be trusted.
type HTTPVerifier struct {
 Audience string
 Resolve func(origin,keyID string)(PeerKey,bool)
 Now func()time.Time
}
func(v HTTPVerifier) VerifyRequest(r *http.Request,body []byte)(AcceptedEvent,error){
 return v.verifyAt(r,body,InboxPath)
}
func(v HTTPVerifier) VerifyMediaRequest(r *http.Request,body []byte)(AcceptedEvent,error){
 return v.verifyAt(r,body,MediaFetchPath)
}
func(v HTTPVerifier) verifyAt(r *http.Request,body []byte,path string)(AcceptedEvent,error){
 fail:=func()(AcceptedEvent,error){return AcceptedEvent{},ErrInvalidSignature}
 if r==nil||r.URL==nil||r.Method!="POST"||!validOrigin(v.Audience)||v.Resolve==nil||r.URL.EscapedPath()!=path||r.URL.RawQuery!=""||r.URL.ForceQuery||r.URL.IsAbs()||r.RequestURI!=path||r.Host!=strings.TrimPrefix(v.Audience,"https://"){return fail()}
 origin,ok:=one(r.Header,"Rinsync-Origin");if !ok||!validOrigin(origin){return fail()}
 aud,ok:=one(r.Header,"Rinsync-Audience");if !ok||aud!=v.Audience{return fail()}
 input,ok:=one(r.Header,"Signature-Input");if !ok||len(input)>1024{return fail()}
 m:=paramsPattern.FindStringSubmatch(input);if m==nil{return fail()}
 created,e:=strconv.ParseInt(m[1],10,64);if e!=nil||strconv.FormatInt(created,10)!=m[1]{return fail()}
 expires,e:=strconv.ParseInt(m[2],10,64);if e!=nil||strconv.FormatInt(expires,10)!=m[2]{return fail()}
 nonce,e:=base64.RawURLEncoding.Strict().DecodeString(m[3]);if e!=nil||len(nonce)!=16{return fail()}
 digest,ok:=one(r.Header,"Content-Digest");if !ok{return fail()}
 sum:=sha256.Sum256(body)
 if digest!="sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":"{return fail()}
 signature,ok:=one(r.Header,"Signature");if !ok||!strings.HasPrefix(signature,"sig1=:")||!strings.HasSuffix(signature,":")||len(signature)!=95{return fail()}
 sig,e:=base64.StdEncoding.Strict().DecodeString(strings.TrimSuffix(strings.TrimPrefix(signature,"sig1=:"),":"));if e!=nil||len(sig)!=64{return fail()}
 peer,ok:=v.Resolve(origin,m[4]);if !ok{return fail()}
 now:=time.Now();if v.Now!=nil{now=v.Now()}
 in:=VerifyInput{Origin:origin,KeyID:m[4],Audience:aud,Nonce:m[3],Created:time.Unix(created,0),Expires:time.Unix(expires,0),Body:body,Digest:sum[:],Base:signatureBase(aud+path,digest,origin,aud,strings.TrimPrefix(input,"sig1=")),Signature:sig}
 if e:=Verify(peer,in,v.Audience,now);e!=nil{return fail()}
 return AcceptedEvent{Origin:origin,Audience:aud,Nonce:m[3],ExpiresAt:in.Expires,Body:bytes.Clone(body)},nil
}
