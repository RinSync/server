package federation

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/tls"
 "encoding/json"
 "errors"
 "fmt"
 "net/http"
 "time"
)

type DeliveryError struct { Status int }
func(e *DeliveryError) Error()string{return fmt.Sprintf("delivery rejected: HTTP %d",e.Status)}
func(e *DeliveryError) Permanent()bool{return e.Status==400||e.Status==403||e.Status==409||e.Status==413||e.Status==422}

type Sender struct {
 origin,keyID string
 key ed25519.PrivateKey
 peers map[string]bool
 client *http.Client
}

// NewSender allows only explicitly configured destination origins. Operators
// must trust their DNS and egress network; automatic discovery is not supported.
func NewSender(origin,keyID string,key ed25519.PrivateKey,destinations []string)(*Sender,error){
 if !validOrigin(origin)||!keyPattern.MatchString(keyID)||len(key)!=ed25519.PrivateKeySize{return nil,errors.New("invalid sender identity")}
 tr:=http.DefaultTransport.(*http.Transport).Clone()
 tr.Proxy=nil
 tr.TLSClientConfig=&tls.Config{MinVersion:tls.VersionTLS12}
 s:=&Sender{origin:origin,keyID:keyID,key:append(ed25519.PrivateKey(nil),key...),peers:map[string]bool{},client:&http.Client{Transport:tr,Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}
 for _,p:=range destinations{if !validOrigin(p){return nil,errors.New("invalid destination")};s.peers[p]=true}
 return s,nil
}

// Deliver sends one attempt. Only 204 is a durable acceptance. The caller
// retains the outbox record and controls retries.
func(s *Sender) Deliver(ctx context.Context,audience string,body []byte)error{
 if s==nil||!s.peers[audience]||len(body)==0||len(body)>1048576{return errors.New("invalid delivery destination or body")}
 var e envelope
 if json.Unmarshal(body,&e)!=nil||e.Version!="0.1"||e.Origin!=s.origin||e.Audience!=audience||e.ID==""||len(e.ID)>256||!eventTypePattern.MatchString(e.Type)||e.Data==nil{return errors.New("invalid event")}
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,audience+InboxPath,bytes.NewReader(body))
 if err!=nil{return err}
 req.Header.Set("Content-Type","application/json")
 if err=SignRequest(req,body,s.origin,audience,s.keyID,s.key,time.Now());err!=nil{return err}
 res,err:=s.client.Do(req)
 if err!=nil{return err}
 defer res.Body.Close()
 if res.StatusCode!=http.StatusNoContent{return &DeliveryError{Status:res.StatusCode}}
 return nil
}
