package controller

import (
	"example.org/shop/internal/dto"
	"example.org/shop/pkg/httpx/response"
	"github.com/gin-gonic/gin"
)

// go-start:route users POST /api/v1/users/disable
func (ctrl *UserController) Disable(ctx *gin.Context) {
	var req dto.UsersDisableRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.BadRequest(ctx, "参数错误")
		return
	}
	resp, err := ctrl.service.Disable(ctx.Request.Context(), &req)
	if err != nil {
		writeUserError(ctx, err)
		return
	}
	response.Success(ctx, resp)
}
