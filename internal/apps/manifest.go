package apps

import (
 "bytes"
 "crypto/ed25519"
 "encoding/base64"
 "encoding/json"
 "errors"
 "io"
 "net/url"
 "strings"
 "time"
)

type Manifest struct {
 Version string `json:"version"`
 Application string `json:"application"`
 Origin string `json:"origin"`
 Name string `json:"name"`
 Scopes []string `json:"scopes"`
 Commands []Command `json:"commands,omitempty"`
 Expires int64 `json:"expires"`
}
type SignedManifest struct {
 Payload string `json:"payload"`
 KeyID string `json:"key_id"`
 Signature string `json:"signature"`
}
type KeyResolver func(origin,keyID string)(ed25519.PublicKey,bool)

func VerifyManifest(s SignedManifest,resolve KeyResolver,now time.Time)(Manifest,error){
 invalid:=errors.New("invalid application manifest")
 var m Manifest
 if resolve==nil||len(s.Payload)>65536||len(s.KeyID)==0||len(s.KeyID)>128||len(s.Signature)!=88{return m,invalid}
 body,err:=base64.StdEncoding.Strict().DecodeString(s.Payload)
 if err!=nil||len(body)==0{return m,invalid}
 d:=json.NewDecoder(bytes.NewReader(body));d.DisallowUnknownFields()
 if d.Decode(&m)!=nil||d.Decode(new(any))!=io.EOF||m.Version!="0.1"||!validResource(m.Application)||strings.TrimSpace(m.Name)==""||len(m.Name)>128||len(m.Scopes)==0{return Manifest{},invalid}
 u,err:=url.Parse(m.Application)
 if err!=nil||m.Origin!="https://"+u.Host||!strings.HasPrefix(u.Path,"/apps/")||len(u.Path)<=len("/apps/"){return Manifest{},invalid}
 if m.Expires<=now.Unix()||m.Expires>now.Add(7*24*time.Hour).Unix(){return Manifest{},invalid}
 seen:=map[string]bool{}
 for _,scope:=range m.Scopes{if !validScope(scope)||seen[scope]{return Manifest{},invalid};seen[scope]=true}
 if !validateCommands(m.Commands)||(len(m.Commands)>0&&!seen["commands.receive"]){return Manifest{},invalid}
 key,ok:=resolve(m.Origin,s.KeyID)
 sig,err:=base64.StdEncoding.Strict().DecodeString(s.Signature)
 if !ok||err!=nil||len(key)!=ed25519.PublicKeySize||len(sig)!=ed25519.SignatureSize||!ed25519.Verify(key,append([]byte("RinSync-Manifest-v0.1\n"),body...),sig){return Manifest{},invalid}
 return m,nil
}
