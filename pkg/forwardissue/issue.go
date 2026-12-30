// Package forwardissue maps known failures to public messages. Never forward raw RPC errors.
package forwardissue

type Problem struct {
	Code, HTTP int
	Slot       string
	message    string
}

func (p *Problem) Error() string { return p.message }
func Lookup(code int, slot string) *Problem {
	p := &Problem{Code: code, HTTP: 400}
	switch code {
	case 46001:
		p.message = "开始日期须为 YYYY-MM-DD，不能早于上海时间今天"
	case 46002:
		p.message = "初始金额须大于零，整数最多 12 位，小数最多 2 位"
	case 46003:
		p.message = "版本与策略不匹配或已不可用，请重新选择版本"
	case 46004:
		label := map[string]string{"selection": "选股", "buy": "买入", "sell": "卖出", "risk": "风控", "position": "仓位", "rebalance": "调仓", "ranking": "排序"}[slot]
		if label == "" {
			label = "交易"
		} else {
			p.Slot = slot
		}
		p.message = label + "规则校验失败，请检查公式及依赖后保存新版本"
	case 46005:
		p.HTTP = 409
		p.message = "生效条件已变化，请重新预览"
	case 46006:
		p.HTTP = 409
		p.message = "报名已截止，请选择开放赛季"
	case 46007:
		p.HTTP = 409
		p.message = "该策略已报名，请查看已有报名"
	case 46008:
		p.HTTP = 503
		p.message = "策略版本服务暂不可用，请重试"
	case 46009:
		p.HTTP = 503
		p.message = "行情服务暂不可用，请重试"
	case 46010:
		p.HTTP = 503
		p.message = "交易日历暂不可用，请重试"
	case 46011:
		p.HTTP = 404
		p.message = "策略已删除或不可用，请重新选择"
	case 46012:
		p.message = "请检查赛季、昵称、参赛名称及公开授权"
	case 46013:
		p.HTTP = 409
		p.message = "提交内容已变化，请重新预览"
	default:
		return nil
	}
	return p
}
