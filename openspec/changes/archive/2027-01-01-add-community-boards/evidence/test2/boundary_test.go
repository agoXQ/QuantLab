package handler
import(
 "testing"
 "database/sql"
 "os"
 "time"
 "errors"
 db "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)
func TestBoardDailyBoundaryEvidence(t *testing.T){
 boardGateway(t)
 conn,e:=sql.Open("postgres",os.Getenv("BOARDS_TEST_DSN")); if e!=nil{t.Fatal(e)};defer conn.Close()
 repo:=db.Dashboard{DB:conn}
 now:=time.Now().In(shanghai)
 days:=[]string{now.AddDate(0,0,-1).Format(time.DateOnly),now.Format(time.DateOnly),now.AddDate(0,0,1).Format(time.DateOnly)}
 ctx:=t.Context()
 vote:=func(i int,user int64,d string)error{return repo.InsertDailyVote(ctx,"300525",days[i],user,d)}
 for _,i:=range []int{0,2}{if !errors.Is(vote(i,3,"up"),db.ErrPollClosed){t.Fatal("out of day accepted")}}
 verify:=func(day int,up int32,mine string){
 p,e:=repo.DailyPolls(ctx,[]db.PollKey{{Code:"300525",Day:days[day]}},1)
 if e!=nil||len(p)!=1||p[0].Mine!=mine||up<0&&p[0].Up!=nil||up>=0&&(p[0].Up==nil||*p[0].Up!=up){t.Fatalf("unexpected pool %+v %v",p,e)}
 }
 verify(0,0,"down");verify(1,-1,"")
 if e:=vote(1,1,"down");e!=nil{t.Fatal(e)};verify(1,0,"down")
 if e:=vote(1,3,"up");e!=nil{t.Fatal(e)};verify(1,500,"down")
 if _,e:=conn.Exec("UPDATE public.security SET stock_name='新简称' WHERE stock_code='300525'");e!=nil{t.Fatal(e)}
 verify(1,500,"down");verify(0,0,"down")
 t.Log("past/future writes rejected, today empty then 0.0% then 50.0%, old result and renamed stock stable")
}
