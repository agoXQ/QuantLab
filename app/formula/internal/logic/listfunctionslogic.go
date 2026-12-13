package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/formula/internal/svc"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/zeromicro/go-zero/core/logx"
)

type ListFunctionsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListFunctionsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListFunctionsLogic {
	return &ListFunctionsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListFunctionsLogic) ListFunctions(in *pb.ListFunctionsRequest) (*pb.ListFunctionsResponse, error) {
	ctx, err := profileContext(l.ctx, in.GetFormulaProfile())
	if err != nil {
		return nil, err
	}
	defs, err := l.svcCtx.FormulaService.ListFunctions(ctx)
	if err != nil {
		l.Logger.Errorf("list functions error: %v", err)
		return &pb.ListFunctionsResponse{FormulaProfile: string(formulaprofile.FromContext(ctx))}, err
	}

	functions := make([]*pb.FunctionDefinition, 0, len(defs))
	for _, def := range defs {
		params := make([]*pb.FunctionParam, len(def.Args))
		for i, arg := range def.Args {
			params[i] = &pb.FunctionParam{
				Name:      arg.Name,
				ParamType: arg.ArgType,
			}
		}
		functions = append(functions, &pb.FunctionDefinition{
			Name:             def.Name,
			Category:         def.Category,
			ReturnType:       def.ReturnType,
			Description:      def.Description,
			DataDependencies: def.DataDependencies,
			Params:           params,
		})
	}

	return &pb.ListFunctionsResponse{FormulaProfile: string(formulaprofile.FromContext(ctx)), Functions: functions}, nil
}
