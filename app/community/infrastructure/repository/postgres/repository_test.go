package postgres

import (
	domComment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	domReaction "github.com/agoXQ/QuantLab/app/community/domain/reaction"
)

var (
	_ domContent.Repository  = (*Repository)(nil)
	_ domComment.Repository  = (*Repository)(nil)
	_ domReaction.Repository = (*Repository)(nil)
)
