package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"{{.Module}}/pkg/httpx/response"
	"{{.Module}}/internal/service"
)

// Controller represents the controller layer
type Controller struct {
	User *UserController
}

// New creates a new controller instance
func New(svc *service.Service) *Controller {
	return &Controller{
		User: NewUserController(svc),
	}
}

// RegisterRoutes 注册全部路由。
// 业务接口全部使用 POST，参数从 JSON 请求体读取；健康探查供容器探针调用。
func (c *Controller) RegisterRoutes(r *gin.Engine) {
	response.RegisterHTTPFailures(r)
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	v1 := r.Group("/api/v1")
	{
		users := v1.Group("/users")
		{
			users.POST("/create", c.User.Create)
			users.POST("/list", c.User.List)
			users.POST("/detail", c.User.Get)
			users.POST("/update", c.User.Update)
			users.POST("/delete", c.User.Delete)
		}
	}
}
