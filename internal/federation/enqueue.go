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

// EnqueueOrdered serializes submissions for one stream across processes.
// Retries of the same event preserve their original sequence.
func EnqueueOrdered(ctx context.Context,tx *sql.Tx,origin,id,audience,stream string,body []byte)error{
 if tx==nil||stream==""||len(stream)>1024{return errors.New("invalid delivery stream")}
 if _,err:=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",origin+"\x1f"+audience+"\x1f"+stream);err!=nil{return err}
 if err:=Enqueue(ctx,tx,origin,id,audience,body);err!=nil{return err}
 var old sql.NullString
 if err:=tx.QueryRowContext(ctx,"SELECT stream_key FROM federation_outbox WHERE origin=$1 AND audience=$2 AND event_id=$3 FOR UPDATE",origin,audience,id).Scan(&old);err!=nil{return err}
 if old.Valid{if old.String!=stream{return ErrEventConflict};return nil}
 _,err:=tx.ExecContext(ctx,"UPDATE federation_outbox SET stream_key=$4,stream_sequence=(SELECT COALESCE(MAX(stream_sequence),0)+1 FROM federation_outbox WHERE origin=$1 AND audience=$2 AND stream_key=$4) WHERE origin=$1 AND audience=$2 AND event_id=$3",origin,audience,id,stream)
 return err
}
