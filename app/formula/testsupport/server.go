//go:build integration

package testsupport

import (
	"github.com/agoXQ/QuantLab/app/formula/internal/config"
	"github.com/agoXQ/QuantLab/app/formula/internal/server"
	"github.com/agoXQ/QuantLab/app/formula/internal/svc"
	"github.com/agoXQ/QuantLab/app/formula/pb"
)

// Formula uses the real compiler with no configured external data sources.
func Formula() pb.FormulaServiceServer {
	return server.NewFormulaServiceServer(svc.NewServiceContext(config.Config{}))
}
