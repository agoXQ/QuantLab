package logic

import (
	"context"
	"encoding/json"

	"github.com/agoXQ/QuantLab/app/formula/internal/svc"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/zeromicro/go-zero/core/logx"
)

type GetASTLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetASTLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetASTLogic {
	return &GetASTLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetASTLogic) GetAST(in *pb.GetASTRequest) (*pb.GetASTResponse, error) {
	ctx, err := profileContext(l.ctx, in.GetFormulaProfile())
	if err != nil {
		return nil, err
	}
	node, err := l.svcCtx.FormulaService.GetAST(ctx, in.Formula)
	if err != nil {
		l.Logger.Errorf("get AST error: %v", err)
		return &pb.GetASTResponse{FormulaProfile: string(formulaprofile.FromContext(ctx))}, err
	}

	astJSON, _ := json.Marshal(node)

	return &pb.GetASTResponse{FormulaProfile: string(formulaprofile.FromContext(ctx)),
		AstJson: string(astJSON),
	}, nil
}
