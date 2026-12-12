package apps

import (
 "context"
 "database/sql"
 "errors"
 "regexp"
)

var actionEventPattern=regexp.MustCompile("^[a-f0-9]{64}$")

type ActionStatus struct {
 EventID string `json:"event_id"`
 Status string `json:"status"`
 MessageID string `json:"message_id,omitempty"`
 HTTPStatus int `json:"http_status,omitempty"`
}

// RemoteStatus exposes only the authenticated application's own send request.
// A delivery acknowledgement means the remote transaction committed.
func RemoteStatus(ctx context.Context,db *sql.DB,origin,application,audience,id string)(ActionStatus,error){
 if db==nil||!actionEventPattern.MatchString(id)||!resourceAt(application,origin,"apps")||audience==origin{return ActionStatus{},ErrInvalid}
 var delivered,cancelled,failed sql.NullTime
 var code sql.NullInt64
 var kind string
 err:=db.QueryRowContext(ctx,"SELECT delivered_at,cancelled_at,failed_at,failure_status,convert_from(body,'UTF8')::jsonb->>'type' FROM federation_outbox WHERE origin=$1 AND audience=$2 AND event_id=$3 AND convert_from(body,'UTF8')::jsonb->>'type' IN ('bot.message.send','interaction.response','bot.message.mutate') AND convert_from(body,'UTF8')::jsonb->'data'->>'application'=$4",origin,audience,id,application).Scan(&delivered,&cancelled,&failed,&code,&kind)
 if errors.Is(err,sql.ErrNoRows){return ActionStatus{},ErrDenied}
 if err!=nil{return ActionStatus{},err}
 out:=ActionStatus{EventID:id,Status:"queued"}
 switch {
 case delivered.Valid:if kind=="bot.message.send"{out.Status="created";out.MessageID=audience+"/messages/"+id}else{out.Status="accepted"}
 case failed.Valid:out.Status="failed";out.HTTPStatus=int(code.Int64)
 case cancelled.Valid:out.Status="cancelled"
 }
 return out,nil
}
