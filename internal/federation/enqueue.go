package federation

import (
 "bytes"
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "io"
)

// Enqueue stores an event within the caller's state-change transaction.
// The caller must derive destination and payload from authorized local state.
func Enqueue(ctx context.Context,tx *sql.Tx,origin,id,audience string,body []byte)error{
 if tx==nil||!validOrigin(origin)||!validOrigin(audience)||id==""||len(id)>256||len(body)==0||len(body)>1048576{return errors.New("invalid outbox event")}
 var e envelope
 d:=json.NewDecoder(bytes.NewReader(body));d.DisallowUnknownFields()
 if d.Decode(&e)!=nil||d.Decode(new(any))!=io.EOF||e.Version!="0.1"||e.ID!=id||e.Origin!=origin||e.Audience!=audience||!eventTypePattern.MatchString(e.Type)||e.Data==nil{return errors.New("invalid outbox envelope")}
 r,err:=tx.ExecContext(ctx,"INSERT INTO federation_outbox(origin,event_id,audience,body) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING",origin,id,audience,body)
 if err!=nil{return err}
 n,err:=r.RowsAffected();if err!=nil{return err}
 if n==1{return nil}
 var old []byte
 if err=tx.QueryRowContext(ctx,"SELECT body FROM federation_outbox WHERE origin=$1 AND event_id=$2 AND audience=$3",origin,id,audience).Scan(&old);err!=nil{return err}
 if !bytes.Equal(old,body){return ErrEventConflict}
 return nil
}
