package federation

import (
 "crypto/ed25519"
 "crypto/rand"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)

func TestHTTPProfile(t *testing.T){
 pub,priv,err:=ed25519.GenerateKey(rand.Reader)
 if err!=nil{t.Fatal(err)}
 now:=time.Now().Truncate(time.Second)
 origin,aud:="https://a.example","https://b.example"
 body:=[]byte(`{"version":"0.1","id":"evt-1","origin":"https://a.example","audience":"https://b.example","type":"command.invoke","data":{}}`)
 v:=HTTPVerifier{Audience:aud,Now:func()time.Time{return now},Resolve:func(o,k string)(PeerKey,bool){return PeerKey{Origin:origin,ID:"key1",PublicKey:pub},o==origin&&k=="key1"}}
 for _,tc:=range []struct{name string; change func(*http.Request); payload []byte; expired bool; valid bool}{
 {"valid",func(*http.Request){},body,false,true},
 {"changed body",func(*http.Request){},[]byte("changed"),false,false},
 {"changed origin",func(r *http.Request){r.Header.Set("Rinsync-Origin","https://c.example")},body,false,false},
 {"changed host",func(r *http.Request){r.Host="c.example"},body,false,false},
 {"changed method",func(r *http.Request){r.Method="GET"},body,false,false},
 {"query",func(r *http.Request){r.URL.RawQuery="x=1"},body,false,false},
 {"duplicate signature",func(r *http.Request){r.Header.Add("Signature",r.Header.Get("Signature"))},body,false,false},
 {"expired",func(*http.Request){},body,true,false},
 }{
 t.Run(tc.name,func(t *testing.T){
 req,err:=http.NewRequest("POST",aud+InboxPath,strings.NewReader(string(body)))
 if err!=nil{t.Fatal(err)}
 stamp:=now;if tc.expired{stamp=now.Add(-3*time.Minute)}
 if err=SignRequest(req,body,origin,aud,"key1",priv,stamp);err!=nil{t.Fatal(err)}
 incoming:=httptest.NewRequest("POST",InboxPath,strings.NewReader(string(body)))
 incoming.Host=req.URL.Host
 incoming.Header=req.Header.Clone()
 tc.change(incoming)
 e,err:=v.VerifyRequest(incoming,tc.payload)
 if (err==nil)!=tc.valid{t.Fatalf("unexpected verification: %v",err)}
 if tc.valid&&(e.Origin!=origin||e.Audience!=aud||e.Nonce==""){t.Fatal("missing authenticated fields")}
 })
 }
}
