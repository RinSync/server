package federation

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "regexp"
 "time"
)

var ErrForbidden=errors.New("federation action forbidden")
var ErrInvalidAction=errors.New("invalid federation action")

const InboxPath = "/federation/v1/inbox"
type ReceiverStore interface { Accept(context.Context,AcceptedEvent)(bool,error) }

// RequestVerifier MUST authenticate the exact method, target URI, body digest,
// origin, audience, nonce and expiry using a trusted key. No default verifier
// is supplied; the handler fails closed until the signature profile is wired.
type RequestVerifier interface {
 VerifyRequest(*http.Request,[]byte)(AcceptedEvent,error)
}

type Receiver struct {
 Store ReceiverStore
 Verifier RequestVerifier
 Audience string
}

var eventTypePattern=regexp.MustCompile("^[a-z][a-z0-9_.-]{0,127}$")
type envelope struct {
 Version string `json:"version"`
 ID string `json:"id"`
 Origin string `json:"origin"`
 Audience string `json:"audience"`
 Type string `json:"type"`
 Data map[string]json.RawMessage `json:"data"`
}

func(h Receiver) ServeHTTP(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost {w.Header().Set("Allow","POST");http.Error(w,"method not allowed",405);return}
 if r.URL.Path!=InboxPath||r.URL.RawQuery!=""||r.URL.ForceQuery {http.NotFound(w,r);return}
 if h.Store==nil||h.Verifier==nil||h.Audience=="" {http.Error(w,"federation unavailable",503);return}
 body,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,1048576))
 if err!=nil {var size *http.MaxBytesError;if errors.As(err,&size){http.Error(w,"body too large",413)}else{http.Error(w,"invalid body",400)};return}
 accepted,err:=h.Verifier.VerifyRequest(r,body)
 if err!=nil||accepted.Origin==""||accepted.Audience!=h.Audience||accepted.Nonce==""||!time.Now().Before(accepted.ExpiresAt){http.Error(w,"unauthorized",401);return}
 var e envelope
 d:=json.NewDecoder(bytes.NewReader(body));d.DisallowUnknownFields()
 if d.Decode(&e)!=nil||d.Decode(new(any))!=io.EOF||e.Version!="0.1"||e.ID==""||len(e.ID)>256||e.Origin!=accepted.Origin||e.Audience!=h.Audience||!eventTypePattern.MatchString(e.Type)||e.Data==nil {http.Error(w,"invalid event",400);return}
 accepted.ID=e.ID
 accepted.Body=body
 _,err=h.Store.Accept(r.Context(),accepted)
 if errors.Is(err,ErrReplay)||errors.Is(err,ErrEventConflict){http.Error(w,"conflicting delivery",409);return}
 if errors.Is(err,ErrForbidden){http.Error(w,"forbidden",403);return}
 if errors.Is(err,ErrInvalidAction){http.Error(w,"invalid action",400);return}
 if err!=nil{http.Error(w,"storage unavailable",503);return}
 w.WriteHeader(http.StatusNoContent)
}
