package controller

import (
	"example.org/shop/pkg/httpx/response"
	"github.com/gin-gonic/gin"
)

// go-start:route users POST /api/v1/users/disable
func (c *Controller) UsersDisable(ctx *gin.Context) {
	var req IDRequest
	if ctx.ShouldBindJSON(&req) != nil {
		response.BadRequest(ctx, "id required")
		return
	}
	svc := c.User.service.User
	user, err := svc.GetByID(ctx.Request.Context(), req.ID)
	if err != nil {
		writeUserError(ctx, err)
		return
	}
	user.Status = 0
	if err = svc.Update(ctx.Request.Context(), user); err != nil {
		writeUserError(ctx, err)
		return
	}
	response.Success(ctx, user)
}
