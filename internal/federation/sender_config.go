package federation

import (
 "crypto/ed25519"
 "encoding/base64"
 "errors"
 "io"
 "os"
 "strings"
)

// LoadSender reads a private seed from an operator-managed file. Only trusted
// registry origins become destinations; never accept destinations from users.
func LoadSender(origin,keyID,path string,peers *PeerRegistry)(*Sender,error){
 if peers==nil{return nil,errors.New("missing sender configuration")}
 key,err:=LoadSigningKey(path)
 if err!=nil{return nil,err}
 destinations:=make([]string,0,len(peers.keys))
 for identity:=range peers.keys{destinations=append(destinations,identity.origin)}
 return NewSender(origin,keyID,key,destinations)
}

// LoadSigningKey loads an operator-managed Ed25519 seed.
func LoadSigningKey(path string)(ed25519.PrivateKey,error){
 if path==""{return nil,errors.New("missing signing seed")}
 f,err:=os.Open(path)
 if err!=nil{return nil,errors.New("cannot open signing seed")}
 defer f.Close()
 info,err:=f.Stat()
 if err!=nil||!info.Mode().IsRegular()||info.Size()>256{return nil,errors.New("invalid signing seed file")}
 data,err:=io.ReadAll(io.LimitReader(f,257))
 if err!=nil||len(data)>256{return nil,errors.New("cannot read signing seed")}
 seed,err:=base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(data)))
 if err!=nil||len(seed)!=ed25519.SeedSize{return nil,errors.New("invalid signing seed")}
 return ed25519.NewKeyFromSeed(seed),nil
}
