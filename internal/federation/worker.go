package federation

import (
 "context"
 "time"
)

// Run polls the durable outbox until cancellation. It does not discard rows
// on delivery failure. The error callback should not log credentials or bodies.
func(o Outbox) Run(ctx context.Context, report func(error)){
 for ctx.Err()==nil {
  attempt,cancel:=context.WithTimeout(ctx,20*time.Second)
  worked,err:=o.RunOne(attempt)
  cancel()
  if ctx.Err()!=nil{return}
  if err!=nil && report!=nil{report(err)}
  if err==nil&&worked{continue}
  timer:=time.NewTimer(time.Second)
  select{case <-ctx.Done():timer.Stop();return;case <-timer.C:}
 }
}
