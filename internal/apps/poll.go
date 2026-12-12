package apps

import (
 "context"
 "database/sql"
 "encoding/json"
)

type QueuedEvent struct {
 Origin string `json:"origin"`
 ID string `json:"id"`
 Envelope json.RawMessage `json:"envelope"`
}
type EventQueue struct{ DB *sql.DB }

// Pending returns unacknowledged events for an authenticated application only.
// Multiple workers may receive the same event; consumers must deduplicate.
func(q EventQueue) Pending(ctx context.Context,application string,limit int)([]QueuedEvent,error){
 if q.DB==nil||application==""||limit<1||limit>50{return nil,ErrInvalid}
 rows,err:=q.DB.QueryContext(ctx,"SELECT e.origin,e.event_id,e.body FROM bot_events e JOIN applications a ON a.id=e.application_id WHERE e.application_id=$1 AND NOT a.disabled AND e.acknowledged_at IS NULL ORDER BY e.received_at,e.origin,e.event_id LIMIT $2",application,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]QueuedEvent{}
 for rows.Next(){var e QueuedEvent;var raw []byte;if err=rows.Scan(&e.Origin,&e.ID,&raw);err!=nil{return nil,err};e.Envelope=json.RawMessage(raw);out=append(out,e)}
 return out,rows.Err()
}

// Acknowledge is idempotent and scoped to the authenticated application.
func(q EventQueue) Acknowledge(ctx context.Context,application,origin,id string)error{
 if q.DB==nil||application==""||origin==""||id==""||len(id)>256{return ErrInvalid}
 r,err:=q.DB.ExecContext(ctx,"UPDATE bot_events SET acknowledged_at=COALESCE(acknowledged_at,now()) WHERE application_id=$1 AND origin=$2 AND event_id=$3",application,origin,id)
 if err!=nil{return err};n,err:=r.RowsAffected();if err!=nil{return err};if n!=1{return ErrDenied};return nil
}
