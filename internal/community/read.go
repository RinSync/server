package community

import (
 "context"
 "encoding/json"
 "github.com/RinSync/server/internal/apps"
 "github.com/RinSync/server/internal/media"
 "time"
)

type Community struct { ID string `json:"id"`; Name string `json:"name"`; Role string `json:"role"` }
type Channel struct { ID string `json:"id"`; Name string `json:"name"` }
type Message struct { ID string `json:"id"`; Author string `json:"author"`; Bot bool `json:"bot"`; Body string `json:"body"`; Embeds []apps.Embed `json:"embeds,omitempty"`; Components []apps.ActionRow `json:"components,omitempty"`; CreatedAt time.Time `json:"created_at"`; EditedAt *time.Time `json:"edited_at,omitempty"`; Attachments []media.Attachment `json:"attachments,omitempty"` }

func(s Store) Communities(ctx context.Context,actor string)([]Community,error){
 rows,err:=s.DB.QueryContext(ctx,"SELECT c.id,c.name,m.role FROM communities c JOIN community_members m ON m.community_id=c.id WHERE m.user_id=$1 ORDER BY c.id LIMIT 200",actor)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Community{}
 for rows.Next(){var c Community;if err=rows.Scan(&c.ID,&c.Name,&c.Role);err!=nil{return nil,err};out=append(out,c)}
 return out,rows.Err()
}
func(s Store) Channels(ctx context.Context,actor,community string)([]Channel,error){
 rows,err:=s.DB.QueryContext(ctx,"SELECT c.id,c.name FROM channels c JOIN community_members m ON m.community_id=c.community_id WHERE m.user_id=$1 AND c.community_id=$2 ORDER BY c.id LIMIT 200",actor,community)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Channel{}
 for rows.Next(){var c Channel;if err=rows.Scan(&c.ID,&c.Name);err!=nil{return nil,err};out=append(out,c)}
 return out,rows.Err()
}
func(s Store) Messages(ctx context.Context,actor,channel string)([]Message,error){
 rows,err:=s.DB.QueryContext(ctx,"SELECT x.id,COALESCE(x.author_id,i.application),x.bot_installation_id IS NOT NULL,x.body,x.created_at,x.edited_at,x.embeds,CASE WHEN i.revoked THEN '[]'::jsonb ELSE x.components END,COALESCE((SELECT jsonb_agg(jsonb_build_object('id',a.id,'filename',a.filename,'content_type',a.content_type,'size',octet_length(a.content),'sha256',encode(a.sha256,'hex')) ORDER BY a.id) FROM media_uploads a WHERE a.message_id=x.id),'[]'::jsonb) FROM messages x LEFT JOIN app_installations i ON i.id=x.bot_installation_id JOIN community_members m ON m.community_id=x.community_id WHERE m.user_id=$1 AND x.channel_id=$2 AND x.deleted_at IS NULL ORDER BY x.created_at DESC,x.id DESC LIMIT 100",actor,channel)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Message{}
 for rows.Next(){var m Message;var raw,components,attachments []byte;if err=rows.Scan(&m.ID,&m.Author,&m.Bot,&m.Body,&m.CreatedAt,&m.EditedAt,&raw,&components,&attachments);err!=nil{return nil,err};if err=json.Unmarshal(raw,&m.Embeds);err!=nil{return nil,err};if err=json.Unmarshal(components,&m.Components);err!=nil{return nil,err};if err=json.Unmarshal(attachments,&m.Attachments);err!=nil{return nil,err};out=append(out,m)}
 return out,rows.Err()
}
