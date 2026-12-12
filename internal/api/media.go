package api

import (
 "errors"
 "io"
 "mime"
 "net/http"
 "strconv"

 "github.com/RinSync/server/internal/media"
)

func(a *API) registerMedia(m *http.ServeMux){
 store:=media.Store{DB:a.Communities.DB,Origin:a.Communities.Origin,Files:a.MediaFiles,Objects:a.MediaObjects,WriteBackend:a.MediaWriteBackend}
 slots:=make(chan struct{},4)
 m.HandleFunc("POST /api/v1/attachments",a.require(func(w http.ResponseWriter,r *http.Request,actor,token string){
  if r.Header.Get("Content-Type")!="application/octet-stream"{fail(w,415,"binary_required");return}
  select{case slots<-struct{}{}:defer func(){<-slots}();default:fail(w,429,"media_busy");return}
  if r.ContentLength>media.MaxBytes{fail(w,413,"attachment_too_large");return}
  data,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,media.MaxBytes))
  if err!=nil{var size *http.MaxBytesError;if errors.As(err,&size){fail(w,413,"attachment_too_large")}else{fail(w,400,"invalid_body")};return}
  q:=r.URL.Query()
  out,err:=store.Upload(r.Context(),actor,q.Get("community_id"),q.Get("filename"),data)
  switch{
  case errors.Is(err,media.ErrInvalid):fail(w,400,"invalid_attachment")
  case errors.Is(err,media.ErrDenied):fail(w,403,"forbidden")
  case errors.Is(err,media.ErrQuota):fail(w,409,"media_quota_exceeded")
  case err!=nil:fail(w,503,"unavailable")
  default:reply(w,201,out)
  }
 }))
 m.HandleFunc("GET /api/v1/attachments",a.require(func(w http.ResponseWriter,r *http.Request,actor,token string){
  select{case slots<-struct{}{}:defer func(){<-slots}();default:fail(w,429,"media_busy");return}
  out,data,err:=store.Download(r.Context(),actor,r.URL.Query().Get("id"))
  switch{
  case errors.Is(err,media.ErrInvalid):fail(w,400,"invalid_attachment");return
  case errors.Is(err,media.ErrDenied):fail(w,404,"not_found");return
  case err!=nil:fail(w,503,"unavailable");return
  }
  w.Header().Set("Content-Type","application/octet-stream")
  w.Header().Set("Content-Disposition",mime.FormatMediaType("attachment",map[string]string{"filename":out.Filename}))
  w.Header().Set("Content-Length",strconv.Itoa(len(data)))
  w.Header().Set("Cache-Control","private, no-store")
  w.Header().Set("X-Content-Type-Options","nosniff")
  w.Header().Set("Content-Security-Policy","sandbox; default-src 'none'")
  w.WriteHeader(200)
  _,_=w.Write(data)
 }))
}
