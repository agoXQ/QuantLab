package logic

import (
	"github.com/agoXQ/QuantLab/app/portfolio/pb"
	"os"
	"strings"
	"testing"
)

func TestVersionSchema(t *testing.T) {
	b, e := os.ReadFile("../svc/schema.sql")
	if e != nil {
		t.Fatal(e)
	}
	for _, field := range []string{"version_id", "draft_version", "request_id", "drawdown_units"} {
		if !strings.Contains(string(b), field) {
			t.Errorf("missing %s", field)
		}
	}
}
func TestVersionAPI(t *testing.T) {
	s := pb.File_api_portfolio_v1_portfolio_proto.Services().Get(0)
	if s.Methods().ByName("SaveVersion") == nil || s.Methods().ByName("ReadVersion") == nil {
		t.Error("missing atomic version contract")
	}
}
