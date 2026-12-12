package apps

import "testing"

func TestIndependentInstallations(t *testing.T) {
 s:=NewStore()
 app:="https://bot.example/app/1"
 a:="https://a.example/community/1"
 b:="https://b.example/community/1"
 ia:="https://a.example/install/1"
 ib:="https://b.example/install/1"
 scopes:=[]string{"messages.write"}
 if _,err:=s.Install(ia,a,app,scopes);err!=nil {t.Fatal(err)}
 scopes[0]="voice.connect"
 if _,err:=s.Install(ib,b,app,[]string{"commands.receive"});err!=nil {t.Fatal(err)}
 if err:=s.Authorize(ia,a,app,"messages.write",1);err!=nil {t.Fatal(err)}
 if err:=s.Authorize(ia,b,app,"messages.write",1);err==nil {t.Fatal("cross-community grant accepted")}
 if err:=s.Authorize(ib,b,app,"messages.write",1);err==nil {t.Fatal("ungranted scope accepted")}
 if err:=s.Authorize(ia,a,app,"voice.connect",1);err==nil {t.Fatal("caller mutated scopes")}
 if err:=s.Revoke(ia,a);err!=nil {t.Fatal(err)}
 if err:=s.Authorize(ia,a,app,"messages.write",1);err==nil {t.Fatal("revoked grant accepted")}
 if err:=s.Authorize(ib,b,app,"commands.receive",1);err!=nil {t.Fatal(err)}
}
