package federation

import (
 "context"
 "errors"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)

type testVerifier struct { err error }
func(v testVerifier) VerifyRequest(_ *http.Request,_ []byte)(AcceptedEvent,error){
 return AcceptedEvent{Origin:"https://a.example",Audience:"https://b.example",Nonce:"n",ExpiresAt:time.Now().Add(time.Minute)},v.err
}
type testInbox struct { calls int; err error }
func(s *testInbox) Accept(_ context.Context,e AcceptedEvent)(bool,error){
 s.calls++
 if e.ID!="evt-1"||len(e.Body)==0{return false,errors.New("invalid accepted event")}
 return true,s.err
}
func TestReceiver(t *testing.T){
 valid:=`{"version":"0.1","id":"evt-1","origin":"https://a.example","audience":"https://b.example","type":"command.invoke","data":{}}`
 for _,tc:=range []struct{name string; verifier RequestVerifier; body string; dbErr error; code,calls int}{
 {"valid",testVerifier{},valid,nil,204,1},
 {"missing verifier",nil,valid,nil,503,0},
 {"bad signature",testVerifier{errors.New("bad signature")},valid,nil,401,0},
 {"wrong audience",testVerifier{},strings.Replace(valid,"https://b.example","https://c.example",1),nil,400,0},
 {"bad version",testVerifier{},strings.Replace(valid,"0.1","0.2",1),nil,400,0},
 {"oversized",testVerifier{},strings.Repeat("x",1048577),nil,413,0},
 {"replay",testVerifier{},valid,ErrReplay,409,1},
 {"storage failure",testVerifier{},valid,errors.New("db unavailable"),503,1},
 }{
 t.Run(tc.name,func(t *testing.T){
 s:=&testInbox{err:tc.dbErr}
 h:=Receiver{Store:s,Verifier:tc.verifier,Audience:"https://b.example"}
 w:=httptest.NewRecorder()
 h.ServeHTTP(w,httptest.NewRequest("POST",InboxPath,strings.NewReader(tc.body)))
 if w.Code!=tc.code||s.calls!=tc.calls{t.Fatalf("status=%d calls=%d",w.Code,s.calls)}
 })
 }
}
