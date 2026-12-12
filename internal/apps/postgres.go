package apps

import (
 "context"
 "database/sql"
 "errors"
)

type PostgresStore struct { DB *sql.DB }

// Install requires a verified manifest and an authenticated community administrator.
func (s PostgresStore) Install(ctx context.Context, id, community, application string, scopes []string) (Installation,error) {
 if s.DB==nil || !validResource(id) || !validResource(community) || !validResource(application) || len(scopes)==0 {return Installation{},ErrInvalid}
 seen:=map[string]bool{}
 for _,v:=range scopes {if !validScope(v)||seen[v] {return Installation{},ErrInvalid};seen[v]=true}
 tx,err:=s.DB.BeginTx(ctx,nil)
 if err!=nil{return Installation{},err}
 defer tx.Rollback()
 r,err:=tx.ExecContext(ctx,"INSERT INTO app_installations(id,community,application) VALUES($1,$2,$3) ON CONFLICT DO NOTHING",id,community,application)
 if err!=nil{return Installation{},err}
 n,err:=r.RowsAffected()
 if err!=nil{return Installation{},err}
 if n!=1{return Installation{},ErrConflict}
 for _,v:=range scopes {
  if _,err=tx.ExecContext(ctx,"INSERT INTO app_installation_scopes(installation_id,scope) VALUES($1,$2)",id,v);err!=nil{return Installation{},err}
 }
 if err=tx.Commit();err!=nil{return Installation{},err}
 return Installation{ID:id,Community:community,Application:application,Epoch:1,Scopes:append([]string(nil),scopes...)},nil
}

// WithAuthorization locks the installation against concurrent revocation for the
// duration of a database action. The callback must enforce resource-level
// permissions using the same transaction, and must not perform external I/O.
func (s PostgresStore) WithAuthorization(ctx context.Context,id,community,application,scope string,epoch uint64, action func(*sql.Tx)error)error{
 if s.DB==nil||action==nil||!validScope(scope)||epoch==0||epoch>9223372036854775807{return ErrDenied}
 tx,err:=s.DB.BeginTx(ctx,nil)
 if err!=nil{return err}
 defer tx.Rollback()
 var current int64
 var revoked bool
 err=tx.QueryRowContext(ctx,"SELECT epoch,revoked FROM app_installations WHERE id=$1 AND community=$2 AND application=$3 FOR SHARE",id,community,application).Scan(&current,&revoked)
 if errors.Is(err,sql.ErrNoRows){return ErrDenied}
 if err!=nil{return err}
 if revoked||uint64(current)!=epoch{return ErrDenied}
 var allowed bool
 err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM app_installation_scopes WHERE installation_id=$1 AND scope=$2)",id,scope).Scan(&allowed)
 if err!=nil{return err}
 if !allowed{return ErrDenied}
 if err=action(tx);err!=nil{return err}
 return tx.Commit()
}

// Revoke requires authenticated community administration.
func(s PostgresStore) Revoke(ctx context.Context,id,community string)error{
 if s.DB==nil{return ErrInvalid}
 r,err:=s.DB.ExecContext(ctx,"UPDATE app_installations SET epoch=CASE WHEN revoked THEN epoch ELSE epoch+1 END,revoked=true WHERE id=$1 AND community=$2",id,community)
 if err!=nil{return err}
 n,err:=r.RowsAffected()
 if err!=nil{return err}
 if n!=1{return ErrDenied}
 return nil
}
