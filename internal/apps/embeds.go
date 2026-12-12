package apps

import (
 "encoding/json"
 "net/url"
 "strings"
 "unicode/utf8"
)

type EmbedField struct {
 Name string `json:"name"`
 Value string `json:"value"`
 Inline bool `json:"inline,omitempty"`
}
type Embed struct {
 Title string `json:"title,omitempty"`
 Description string `json:"description,omitempty"`
 URL string `json:"url,omitempty"`
 Color *int `json:"color,omitempty"`
 Footer string `json:"footer,omitempty"`
 Fields []EmbedField `json:"fields,omitempty"`
}

func validEmbedURL(s string)bool{
 if s==""{return true}
 if len(s)>2048||strings.ContainsAny(s,"\r\n\t"){return false}
 u,err:=url.Parse(s)
 return err==nil&&u.Scheme=="https"&&u.Hostname()!=""&&u.User==nil
}

// ValidateEmbeds bounds text, links, field counts and total payload.
// Links are data only: this code never fetches their destinations.
func ValidateEmbeds(embeds []Embed)bool{
 if len(embeds)>10{return false}
 total:=0
 validText:=func(v string,max int)bool{
  total+=utf8.RuneCountInString(v)
  return utf8.ValidString(v)&&!strings.ContainsRune(v,0)&&utf8.RuneCountInString(v)<=max
 }
 for _,e:=range embeds{
  if !validText(e.Title,256)||!validText(e.Description,4096)||!validText(e.Footer,2048)||!validEmbedURL(e.URL)||len(e.Fields)>25{return false}
  if e.Color!=nil&&(*e.Color<0||*e.Color>16777215){return false}
  if strings.TrimSpace(e.Title)==""&&strings.TrimSpace(e.Description)==""&&strings.TrimSpace(e.Footer)==""&&len(e.Fields)==0{return false}
  for _,f:=range e.Fields{
   if strings.TrimSpace(f.Name)==""||strings.TrimSpace(f.Value)==""||!validText(f.Name,256)||!validText(f.Value,1024){return false}
  }
 }
 if total>6000{return false}
 b,err:=json.Marshal(embeds)
 return err==nil&&len(b)<=32768
}

func encodeEmbeds(embeds []Embed)(string,error){
 if !ValidateEmbeds(embeds){return "",ErrInvalid}
 if embeds==nil{embeds=[]Embed{}}
 b,err:=json.Marshal(embeds)
 return string(b),err
}
