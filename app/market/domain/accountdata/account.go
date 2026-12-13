package accountdata

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var ErrAccess = errors.New("账户公式数据访问未授权")
var ErrInvalid = errors.New("账户公式数据格式无效")

type Data struct {
	Portfolios map[string][]string `json:"portfolios"`
	Blocks     map[string][]string `json:"blocks"`
	Markers    map[string]string   `json:"markers"`
}

var securityCode = regexp.MustCompile(`^[0-9]{6}\.(SH|SZ|BJ)$`)

func Validate(data Data) error {
	for _, groups := range []map[string][]string{data.Portfolios, data.Blocks} {
		if len(groups) > 200 {
			return fmt.Errorf("%w: 每类最多 200 个集合", ErrInvalid)
		}
		for name, codes := range groups {
			if name == "" || len(name) > 120 || strings.TrimSpace(name) != name || strings.ContainsAny(name, ",，\r\n\x00") {
				return fmt.Errorf("%w: 集合名称无效", ErrInvalid)
			}
			seen := make(map[string]bool, len(codes))
			for _, code := range codes {
				if !securityCode.MatchString(code) || seen[code] {
					return fmt.Errorf("%w: 证券须使用含市场后缀的代码且集合内不可重复", ErrInvalid)
				}
				seen[code] = true
			}
		}
	}
	for code, text := range data.Markers {
		if !securityCode.MatchString(code) || len(text) > 512 || strings.ContainsRune(text, 0) {
			return fmt.Errorf("%w: 证券标识无效", ErrInvalid)
		}
	}
	return nil
}
