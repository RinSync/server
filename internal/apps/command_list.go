package apps

import (
 "context"
)

type AvailableCommand struct {
 Installation string `json:"installation_id"`
 Application string `json:"application"`
 Name string `json:"name"`
 Description string `json:"description"`
 Options []CommandOption `json:"options"`
}

// AvailableCommands lists only approved commands in a community the actor can access.
func(s Installer) AvailableCommands(ctx context.Context,actor,community string)([]AvailableCommand,error){
 if s.DB==nil||actor==""||!resourceAt(community,s.Origin,"communities"){return nil,ErrInvalid}
 var member bool
 if err:=s.DB.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM community_members WHERE community_id=$1 AND user_id=$2)",community,actor).Scan(&member);err!=nil{return nil,err}
 if !member{return nil,ErrDenied}
 rows,err:=s.DB.QueryContext(ctx,"SELECT i.id,i.application,c.name,c.description,c.options FROM app_installations i JOIN installation_commands c ON c.installation_id=i.id JOIN app_installation_scopes s ON s.installation_id=i.id JOIN community_members m ON m.community_id=i.community WHERE i.community=$1 AND m.user_id=$2 AND NOT i.revoked AND s.scope='commands.receive' ORDER BY c.name,i.id LIMIT 1000",community,actor)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]AvailableCommand{}
 for rows.Next(){var c AvailableCommand;var raw []byte;if err=rows.Scan(&c.Installation,&c.Application,&c.Name,&c.Description,&raw);err!=nil{return nil,err};c.Options,err=decodeOptions(raw);if err!=nil{return nil,err};out=append(out,c)}
 return out,rows.Err()
}
