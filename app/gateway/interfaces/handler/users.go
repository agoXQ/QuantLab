package handler

import (
	"log"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	backtestpb "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
)

// registerUsers mounts the /api/v1/users routes. Public routes
// (register/login/get) sit behind optional auth; mutating routes
// (profile/follow) require auth.
func (h *Handler) registerUsers(rg *gin.RouterGroup) {
	u := rg.Group("/users")
	u.POST("/register", h.userRegister)
	u.POST("/login", h.userLogin)
	u.POST("/token/refresh", h.userRefreshToken)
	u.POST("/:id/password", h.userChangePassword)
	u.PATCH("/:id/account", h.userUpdateAccount)

	u.GET("/:id", h.userGet)
	u.GET("/:id/profile", h.userProfile)
	u.PUT("/:id/profile", h.userUpdateProfile)
	u.POST("/:id/follow", h.userFollow)
	u.DELETE("/:id/follow", h.userUnfollow)
	u.GET("/:id/followers", h.userFollowers)
	u.GET("/:id/following", h.userFollowing)
}

func (h *Handler) userRegister(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Email    string `json:"email" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.User.Register(c.Request.Context(), &userpb.RegisterRequest{
		Username: req.Username, Email: req.Email, Password: req.Password,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"user_id": out.UserId})
}

func (h *Handler) userLogin(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.User.Login(c.Request.Context(), &userpb.LoginRequest{
		Email: req.Email, Password: req.Password,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{
		"user_id":       out.UserId,
		"access_token":  out.AccessToken,
		"refresh_token": out.RefreshToken,
	})
}

func (h *Handler) userGet(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.User.GetUser(c.Request.Context(), &userpb.GetUserRequest{UserId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"user": out.User})
}

func (h *Handler) userProfile(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.User.GetProfile(c.Request.Context(), &userpb.GetProfileRequest{UserId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}

	// Strategy/backtest counters stored on the user row are event-driven
	// materialized values. They can be stale when Kafka was disabled or
	// when historical events have expired, so prefer exact counts from
	// each owning service and retain the materialized values only as a
	// graceful fallback while a dependency is unavailable.
	strategyCount, backtestCount := out.StrategyCount, out.BacktestCount
	outgoingCtx := middleware.Outgoing(c)
	var wg sync.WaitGroup
	if h.svc.Strategy != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			count, countErr := h.svc.Strategy.CountStrategies(outgoingCtx, &strategypb.CountStrategiesRequest{AuthorId: id})
			if countErr != nil {
				log.Printf("[gateway] profile strategy count user=%d: %v", id, countErr)
				return
			}
			strategyCount = count.GetCount()
		}()
	}
	if h.svc.Backtest != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			count, countErr := h.svc.Backtest.CountBacktests(outgoingCtx, &backtestpb.CountBacktestsRequest{UserId: id})
			if countErr != nil {
				log.Printf("[gateway] profile backtest count user=%d: %v", id, countErr)
				return
			}
			backtestCount = count.GetCount()
		}()
	}
	wg.Wait()
	response.OK(c, gin.H{
		"user":            out.User,
		"follower_count":  out.FollowerCount,
		"following_count": out.FollowingCount,
		"strategy_count":  strategyCount,
		"backtest_count":  backtestCount,
	})
}

func (h *Handler) userUpdateProfile(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !requireSelf(c, id) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var req struct {
		Nickname *string `json:"nickname"`
		Avatar   *string `json:"avatar"`
		Bio      *string `json:"bio"`
		Location *string `json:"location"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	r := &userpb.UpdateProfileRequest{}
	if req.Nickname != nil {
		r.Nickname = *req.Nickname
	}
	if req.Avatar != nil {
		r.Avatar = *req.Avatar
	}
	if req.Bio != nil {
		r.Bio = *req.Bio
	}
	if req.Location != nil {
		r.Location = *req.Location
	}
	if _, err := h.svc.User.UpdateProfile(middleware.Outgoing(c), r); err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{})
}

func (h *Handler) userFollow(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	followeeID, ok := parseID(c, "id")
	if !ok {
		return
	}
	// FollowRequest carries only followee_id; the follower is the
	// authenticated caller resolved by the downstream gRPC interceptor.
	if _, err := h.svc.User.Follow(middleware.Outgoing(c), &userpb.FollowRequest{
		FolloweeId: followeeID,
	}); err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"followee_id": followeeID})
}

func (h *Handler) userUnfollow(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	followeeID, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.svc.User.Unfollow(middleware.Outgoing(c), &userpb.UnfollowRequest{
		FolloweeId: followeeID,
	}); err != nil {
		grpcErr(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) userFollowers(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.User.GetFollowers(c.Request.Context(), &userpb.GetFollowersRequest{
		UserId: id, Limit: queryLimit(c), Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)},
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Followers}, out.Cursor)
}

func (h *Handler) userFollowing(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.User.GetFollowing(c.Request.Context(), &userpb.GetFollowingRequest{
		UserId: id, Limit: queryLimit(c), Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)},
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Following}, out.Cursor)
}

func (h *Handler) userRefreshToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.User.RefreshToken(c.Request.Context(), &userpb.RefreshTokenRequest{
		RefreshToken: req.RefreshToken,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{
		"user_id":       out.UserId,
		"access_token":  out.AccessToken,
		"refresh_token": out.RefreshToken,
		"expires_in":    out.ExpiresIn,
	})
}

func (h *Handler) userChangePassword(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !requireSelf(c, id) {
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password" binding:"required"`
		NewPassword     string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	if _, err := h.svc.User.ChangePassword(middleware.Outgoing(c), &userpb.ChangePasswordRequest{
		CurrentPassword: req.CurrentPassword,
		NewPassword:     req.NewPassword,
	}); err != nil {
		grpcErr(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) userUpdateAccount(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !requireSelf(c, id) {
		return
	}
	var req struct {
		Status         *int32  `json:"status"`
		CreatorStatus  *int32  `json:"creator_status"`
		VerifiedStatus *int32  `json:"verified_status"`
		MembershipTier *string `json:"membership_tier"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	r := &userpb.UpdateAccountRequest{UserId: id}
	if req.Status != nil {
		r.Status = *req.Status
	}
	if req.CreatorStatus != nil {
		r.CreatorStatus = *req.CreatorStatus
	}
	if req.VerifiedStatus != nil {
		r.VerifiedStatus = *req.VerifiedStatus
	}
	if req.MembershipTier != nil {
		r.MembershipTier = *req.MembershipTier
	}
	out, err := h.svc.User.UpdateAccount(middleware.Outgoing(c), r)
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"user": out.User})
}
