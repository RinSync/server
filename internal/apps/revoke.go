package apps

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "net/url"
 "crypto/sha256"
 "encoding/hex"
 "github.com/RinSync/server/internal/federation"
)

type Revocation struct {
 Installation string `json:"installation_id"`
 Application string `json:"application"`
 Epoch uint64 `json:"epoch"`
}

// Revoke checks administrator membership and changes the authoritative grant.
// Unsent events are cancelled in the same transaction.
func(s Installer) Revoke(ctx context.Context,actor,community,installation string)error{
 if s.DB==nil||!resourceAt(community,s.Origin,"communities")||!resourceAt(installation,s.Origin,"installations"){return ErrInvalid}
 tx,err:=s.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var role string
 err=tx.QueryRowContext(ctx,"SELECT role FROM community_members WHERE community_id=$1 AND user_id=$2 FOR SHARE",community,actor).Scan(&role)
 if errors.Is(err,sql.ErrNoRows){return ErrDenied};if err!=nil{return err}
 if role!="owner"&&role!="admin"{return ErrDenied}
 var d Revocation
 d.Installation=installation
 err=tx.QueryRowContext(ctx,"UPDATE app_installations SET epoch=CASE WHEN revoked THEN epoch ELSE epoch+1 END,revoked=true WHERE id=$1 AND community=$2 RETURNING application,epoch",installation,community).Scan(&d.Application,&d.Epoch)
 if errors.Is(err,sql.ErrNoRows){return ErrDenied};if err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"UPDATE federation_outbox SET cancelled_at=now() WHERE origin=$1 AND delivered_at IS NULL AND cancelled_at IS NULL AND convert_from(body,'UTF8')::jsonb->>'type' IN ('message.created','interaction.created','component.interaction','modal.submitted') AND convert_from(body,'UTF8')::jsonb->'data'->>'installation_id'=$2",s.Origin,installation);err!=nil{return err}
 u,err:=url.Parse(d.Application);if err!=nil||!validResource(d.Application){return ErrInvalid}
 audience:="https://"+u.Host
 if audience==s.Origin{
  if _,err=tx.ExecContext(ctx,"UPDATE bot_events SET acknowledged_at=COALESCE(acknowledged_at,now()) WHERE application_id=$1 AND body->'data'->>'installation_id'=$2",d.Application,installation);err!=nil{return err}
 }else{
  h:=sha256.Sum256([]byte("revoke:"+installation))
  id:=hex.EncodeToString(h[:])
  body,err:=json.Marshal(map[string]any{"version":"0.1","id":id,"origin":s.Origin,"audience":audience,"type":"installation.revoked","data":d})
  if err!=nil{return err}
  if err=federation.Enqueue(ctx,tx,s.Origin,id,audience,body);err!=nil{return err}
 }
 return tx.Commit()
}

func AcceptRevocation(ctx context.Context,tx *sql.Tx,origin,audience string,d Revocation)error{
 if !resourceAt(d.Installation,origin,"installations")||!resourceAt(d.Application,audience,"apps")||d.Epoch<2||d.Epoch>9223372036854775807{return ErrInvalid}
 // Serialize message projection and revocation for this installation.
 if _,err:=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",d.Installation);err!=nil{return err}
 _,err:=tx.ExecContext(ctx,"INSERT INTO remote_installation_revocations(installation_id,origin,application_id,epoch) SELECT $1,$2,id,$4 FROM applications WHERE id=$3 ON CONFLICT(installation_id) DO UPDATE SET epoch=GREATEST(remote_installation_revocations.epoch,EXCLUDED.epoch) WHERE remote_installation_revocations.origin=EXCLUDED.origin AND remote_installation_revocations.application_id=EXCLUDED.application_id",d.Installation,origin,d.Application,d.Epoch)
 if err!=nil{return err}
 _,err=tx.ExecContext(ctx,"UPDATE bot_events SET acknowledged_at=COALESCE(acknowledged_at,now()) WHERE origin=$1 AND application_id=$2 AND body->'data'->>'installation_id'=$3",origin,d.Application,d.Installation)
 return err
}
