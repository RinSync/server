package apps

import (
 "context"
 "database/sql"
 "errors"
 "encoding/json"
 "time"
)

type Followup struct {
 ID string `json:"id"`
 Ephemeral bool `json:"ephemeral"`
 Body string `json:"body"`
 Embeds []Embed `json:"embeds,omitempty"`
 Components []ActionRow `json:"components,omitempty"`
 CreatedAt time.Time `json:"created_at"`
}

// ReadFollowups filters visibility in SQL, before any content is returned.
func(s Installer) ReadFollowups(ctx context.Context,actor,id string)([]Followup,error){
 if s.DB==nil||actor==""||!resourceAt(id,s.Origin,"interactions"){return nil,ErrInvalid}
 tx,err:=s.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead})
 if err!=nil{return nil,err};defer tx.Rollback()
 var permitted bool
 err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM command_interactions c JOIN community_members m ON m.community_id=c.community_id AND m.user_id=$2 LEFT JOIN interaction_responses r ON r.interaction_id=c.id WHERE c.id=$1 AND (c.actor_id=$2 OR (r.state IN ('responded','deleted') AND NOT r.ephemeral)))",id,actor).Scan(&permitted)
 if err!=nil{return nil,err};if !permitted{return nil,ErrDenied}
 rows,err:=tx.QueryContext(ctx,"SELECT f.id,f.ephemeral,f.body,f.created_at,f.embeds,CASE WHEN i.revoked THEN '[]'::jsonb ELSE f.components END FROM interaction_followups f JOIN command_interactions c ON c.id=f.interaction_id JOIN app_installations i ON i.id=c.installation_id WHERE f.interaction_id=$1 AND (NOT f.ephemeral OR c.actor_id=$2) ORDER BY f.created_at,f.id LIMIT 100",id,actor)
 if errors.Is(err,sql.ErrNoRows){return []Followup{},nil};if err!=nil{return nil,err}
 defer rows.Close()
 out:=[]Followup{}
 for rows.Next(){var f Followup;var raw,controls []byte;if err=rows.Scan(&f.ID,&f.Ephemeral,&f.Body,&f.CreatedAt,&raw,&controls);err!=nil{return nil,err};if err=json.Unmarshal(raw,&f.Embeds);err!=nil{return nil,err};if err=json.Unmarshal(controls,&f.Components);err!=nil{return nil,err};out=append(out,f)}
 if err=rows.Err();err!=nil{return nil,err};rows.Close()
 if err=tx.Commit();err!=nil{return nil,err};return out,nil
}
