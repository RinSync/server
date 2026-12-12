package apps

import (
 "bytes"
 "context"
 "database/sql"
 "encoding/json"
 "strconv"
 "unicode/utf8"
)

type CommandOption struct {
 Name string `json:"name"`
 Description string `json:"description"`
 Type string `json:"type"`
 Required bool `json:"required"`
}

func validOptions(options []CommandOption)bool{
 if len(options)>25{return false}
 seen:=map[string]bool{}
 for _,o:=range options{
  if !commandName.MatchString(o.Name)||seen[o.Name]||!utf8.ValidString(o.Description)||len(o.Description)==0||len(o.Description)>256{return false}
  switch o.Type{case "string","integer","boolean","user","channel":default:return false}
  seen[o.Name]=true
 }
 return true
}

// ValidateArguments rejects missing required values, unknown keys and wrong JSON types.
func ValidateArguments(options []CommandOption,args map[string]json.RawMessage)bool{
 if !validOptions(options)||len(args)>len(options){return false}
 known:=map[string]bool{}
 for _,o:=range options{
  known[o.Name]=true
  raw,ok:=args[o.Name]
  if !ok{if o.Required{return false};continue}
  raw=bytes.TrimSpace(raw)
  switch o.Type{
  case "string","user","channel":
   var v string
   if len(raw)==0||raw[0]!='"'||json.Unmarshal(raw,&v)!=nil||!utf8.ValidString(v)||len(v)>2048{return false}
   if o.Type!="string"&&!validResource(v){return false}
  case "integer":
   n,err:=strconv.ParseInt(string(raw),10,64)
   if err!=nil||n>9007199254740991||n < -9007199254740991{return false}
  case "boolean":
   if string(raw)!="true"&&string(raw)!="false"{return false}
  }
 }
 for k:=range args{if !known[k]{return false}}
 return true
}

func encodeOptions(options []CommandOption)(string,error){
 if options==nil{options=[]CommandOption{}}
 b,err:=json.Marshal(options)
 return string(b),err
}
func decodeOptions(raw []byte)([]CommandOption,error){
 var options []CommandOption
 if json.Unmarshal(raw,&options)!=nil||!validOptions(options){return nil,ErrInvalid}
 return options,nil
}

// The community authority checks resource references against its own state.
func checkReferences(ctx context.Context,tx *sql.Tx,community string,options []CommandOption,args map[string]json.RawMessage)error{
 for _,o:=range options{
  raw,ok:=args[o.Name];if !ok{continue}
  if o.Type!="user"&&o.Type!="channel"{continue}
  var id string
  if json.Unmarshal(raw,&id)!=nil{return ErrInvalid}
  var found bool
  query:="SELECT EXISTS(SELECT 1 FROM community_members WHERE community_id=$1 AND user_id=$2)"
  if o.Type=="channel"{query="SELECT EXISTS(SELECT 1 FROM channels WHERE community_id=$1 AND id=$2)"}
  if err:=tx.QueryRowContext(ctx,query,community,id).Scan(&found);err!=nil{return err}
  if !found{return ErrDenied}
 }
 return nil
}
