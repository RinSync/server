package federation

import (
 "bytes"
 "crypto/ed25519"
 "encoding/base64"
 "encoding/json"
 "errors"
 "io"
)

type peerIdentity struct { origin, keyID string }
type PeerRegistry struct { keys map[peerIdentity]ed25519.PublicKey }
type peerConfig struct {
 Origin string `json:"origin"`
 KeyID string `json:"key_id"`
 PublicKey string `json:"public_key"`
}

// LoadPeers reads operator-approved keys. No remote discovery is performed.
func LoadPeers(r io.Reader)(*PeerRegistry,error){
 if r==nil{return nil,errors.New("missing peer configuration")}
 data,err:=io.ReadAll(io.LimitReader(r,1048577))
 if err!=nil||len(data)>1048576{return nil,errors.New("invalid peer configuration size")}
 var records []peerConfig
 d:=json.NewDecoder(bytes.NewReader(data));d.DisallowUnknownFields()
 if d.Decode(&records)!=nil||d.Decode(new(any))!=io.EOF||len(records)==0{return nil,errors.New("invalid peer configuration")}
 p:=&PeerRegistry{keys:make(map[peerIdentity]ed25519.PublicKey)}
 for _,record:=range records{
  key,err:=base64.StdEncoding.Strict().DecodeString(record.PublicKey)
  i:=peerIdentity{record.Origin,record.KeyID}
  if err!=nil||len(key)!=ed25519.PublicKeySize||!validOrigin(record.Origin)||!keyPattern.MatchString(record.KeyID)||p.keys[i]!=nil{return nil,errors.New("invalid or duplicate peer key")}
  p.keys[i]=ed25519.PublicKey(key)
 }
 return p,nil
}
func(p *PeerRegistry) Resolve(origin,keyID string)(PeerKey,bool){
 if p==nil{return PeerKey{},false}
 k,ok:=p.keys[peerIdentity{origin,keyID}]
 if !ok{return PeerKey{},false}
 return PeerKey{Origin:origin,ID:keyID,PublicKey:append(ed25519.PublicKey(nil),k...)},true
}

// AllowsOrigin reports whether an operator configured at least one trusted key.
func(p *PeerRegistry) AllowsOrigin(origin string)bool{
 if p==nil{return false}
 for k:=range p.keys{if k.origin==origin{return true}}
 return false
}
