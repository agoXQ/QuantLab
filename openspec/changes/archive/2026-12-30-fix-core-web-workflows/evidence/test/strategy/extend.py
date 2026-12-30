"""From the testRun 1 backend root. Add a test file through Go's overlay only."""
from pathlib import Path
import tempfile, os, json, subprocess
folder = Path(__file__).resolve().parent
base = Path.cwd() / 'app/gateway/interfaces/handler'
src = (base / 'portfolio_workflow_integration_test.go').read_text()
# Reuse the candidate's isolated DB schema, servers, strategy fixtures and synthetic caller only.
setup = src[:src.index('\th.registerPortfolios')].replace('"encoding/json"', '"net/http"').replace('\n\t"fmt"', '')
setup = setup.replace('TestPortfolioWorkflow(t', 'TestStrategyAcceptance(t')
added = r'''
	_, err = db.Exec(`INSERT INTO strategy(id,author_id,title,status,visibility,current_version_id) VALUES
	  (103,71,'未保存版本','DRAFT','PRIVATE',NULL), (104,71,'已归档','ARCHIVED','PRIVATE',404), (105,72,'他人私有','DRAFT','PRIVATE',405);
	  INSERT INTO strategy_version(id,strategy_id,version_no,formula_text) VALUES
	  (404,104,'1','CLOSE>10'), (405,105,'1','CLOSE>11')`)
	must(err)
	h.registerPortfolios(r.Group("/api/v1"))
	h.registerStrategies(r.Group("/api/v1"))
	r.POST("/fixture/:visibility",func(c *gin.Context){
		v:=c.Param("visibility")
		if v!="PRIVATE" && v!="PUBLIC"{c.Status(400);return}
		_, e:=db.Exec("UPDATE strategy SET visibility=$1 WHERE id=2",v)
		if e!=nil{c.Status(500);return}
		c.Status(http.StatusNoContent)
	})
	s:=httptest.NewServer(r)
	defer s.Close()
	cmd:=exec.CommandContext(t.Context(),"node",os.Getenv("AC_SCRIPT"))
	cmd.Dir=os.Getenv("QL_PORTFOLIO_FE")
	cmd.Env=append(os.Environ(),"QL_PICKER_GATEWAY="+s.URL)
	b,err:=cmd.CombinedOutput()
	t.Log(string(b))
	must(err)
	var valid bool
	must(db.QueryRow("SELECT count(*)=1 AND bool_and(owner_id=71 AND status=$1 AND visibility=$2 AND current_version=0 AND draft_version=1) FROM portfolio",common.Status_DRAFT,common.Visibility_PRIVATE).Scan(&valid))
	if !valid{t.Fatal("expected one private portfolio")}
	var n int
	must(db.QueryRow("SELECT count(*) FROM portfolio_version").Scan(&n))
	if n!=1{t.Fatalf("expected one portfolio version, got %d",n)}
	t.Log("DB owner=71 private drafts=1 versions=1 published=0")
}
'''
with tempfile.TemporaryDirectory() as temp:
    source = Path(temp) / "acceptance_test.go"
    source.write_text(setup + added)
    dest = base / "strategy_ac_test.go"
    assert not dest.exists()
    mapping = Path(temp) / "overlay.json"
    mapping.write_text(json.dumps({"Replace": {str(dest): str(source)}}))
    env = dict(os.environ, AC_SCRIPT=str(folder / 'gateway-extra.mjs'))
    raise SystemExit(subprocess.call(['go', 'test', '-overlay', str(mapping), '-count=1', '-tags', 'integration', '-v', './app/gateway/interfaces/handler', '-run', '^TestStrategyAcceptance$'], env=env))
