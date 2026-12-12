package federation

import (
 "crypto/ed25519"
 "crypto/sha256"
 "crypto/subtle"
 "errors"
 "time"
)

var ErrInvalidSignature = errors.New("invalid federation signature")

// PeerKey is obtained from an explicitly trusted peer configuration.
type PeerKey struct {
 Origin string
 ID string
 PublicKey ed25519.PublicKey
}

// VerifyInput contains the already parsed signature parameters and signature
// base. The HTTP layer must construct Base from RFC 9421 covered components;
// never accept a signature base supplied directly by the remote caller.
type VerifyInput struct {
 Origin, KeyID, Audience, Nonce string
 Created, Expires time.Time
 Body, Digest, Base, Signature []byte
}

// Verify checks the cryptographic primitive and peer/time/digest constraints.
// It is not a complete HTTP Message Signatures parser or authorization layer.
func Verify(peer PeerKey, in VerifyInput, audience string, now time.Time) error {
 if peer.Origin=="" || peer.Origin!=in.Origin || peer.ID=="" || peer.ID!=in.KeyID ||
 audience=="" || audience!=in.Audience || in.Nonce=="" ||
 len(in.Nonce)>256 || len(in.Body)==0 || len(in.Body)>1048576 ||
 len(in.Base)==0 || len(in.Base)>16384 ||
 len(peer.PublicKey)!=ed25519.PublicKeySize || len(in.Signature)!=ed25519.SignatureSize ||
 in.Created.After(now.Add(30*time.Second)) || !now.Before(in.Expires) ||
 !in.Created.Before(in.Expires) || in.Expires.Sub(in.Created)>5*time.Minute {
 return ErrInvalidSignature
 }
 digest:=sha256.Sum256(in.Body)
 if subtle.ConstantTimeCompare(digest[:],in.Digest)!=1 || !ed25519.Verify(peer.PublicKey,in.Base,in.Signature) {
 return ErrInvalidSignature
 }
 return nil
}
