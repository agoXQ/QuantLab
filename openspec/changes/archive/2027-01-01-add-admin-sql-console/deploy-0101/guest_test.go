package main
import (
 "net/http"
 "net/http/httptest"
 "os"
 "os/exec"
 "testing"
)
func TestReleaseGuestProbe(t *testing.T) {
 t.Setenv("QUANTLAB_SQL_ORIGIN","https://quantlab.wang")
 for _,state:=range []string{"false","true"} {
  t.Run(state,func(t *testing.T){
   t.Setenv("QUANTLAB_SQL_ENABLED",state)
   s:=httptest.NewServer(newSQLGateway(nil,http.NotFoundHandler()))
   defer s.Close()
   cmd:=exec.Command("python3","-IB",os.Getenv("PROBE_ADAPTER"),os.Getenv("SMOKE_SRC"),s.URL,state)
   if out,e:=cmd.CombinedOutput();e!=nil {t.Fatalf("%v %s",e,out)} else {t.Log(string(out))}
  })
 }
}