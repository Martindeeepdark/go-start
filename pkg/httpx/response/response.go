package response

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

func writer(c *gin.Context) http.ResponseWriter {
	if id := c.GetString("trace_id"); id != "" {
		c.Header("X-Trace-ID", id)
	}
	return c.Writer
}

func Success(c *gin.Context, data any) { Write(writer(c), c.Request, data, nil) }
func OK(c *gin.Context, data any)      { Success(c, data) }
func Created(c *gin.Context, data any) {
	send(writer(c), c.Request, http.StatusCreated, Response{Message: "created", Data: data})
}
func SuccessWithMessage(c *gin.Context, msg string, data any) {
	WriteCode(writer(c), c.Request, CodeSuccess, msg, data)
}
func Fail(c *gin.Context, err error)                     { Write(writer(c), c.Request, nil, err) }
func Error(c *gin.Context, code int, msg string)         { ErrorWithData(c, code, msg, nil) }
func ErrorWithCode(c *gin.Context, code int, msg string) { Error(c, code, msg) }
func ErrorWithData(c *gin.Context, code int, msg string, data any) {
	WriteCode(writer(c), c.Request, code, msg, data)
}
func BadRequest(c *gin.Context, msg string) { Error(c, CodeInvalidParams, msg) }

// NotFound reports a missing record on an existing route.
func NotFound(c *gin.Context, msg string)      { Error(c, CodeNotFound, msg) }
func Unauthorized(c *gin.Context, msg string)  { Error(c, CodeUnauthorized, msg) }
func Forbidden(c *gin.Context, msg string)     { Error(c, CodeForbidden, msg) }
func InternalError(c *gin.Context, msg string) { Error(c, CodeInternalError, msg) }

type PaginatedData struct {
	Items      any   `json:"items"`
	Total      int64 `json:"total"`
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalPages int   `json:"total_pages"`
}

func Paginated(c *gin.Context, items any, total int64, page, pageSize int) {
	if pageSize <= 0 {
		BadRequest(c, "无效的分页大小")
		return
	}
	pages := int(total) / pageSize
	if int(total)%pageSize > 0 {
		pages++
	}
	Success(c, PaginatedData{items, total, page, pageSize, pages})
}

type PageData struct {
	List     any   `json:"list"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

func Page(c *gin.Context, list any, total int64, page, size int) {
	Success(c, gin.H{"total": total, "list": list, "page": page, "size": size})
}

// FailLookup exposes only the known sentinel, never a wrapped storage error.
func FailLookup(c *gin.Context, err, missing error) {
	if errors.Is(err, missing) {
		NotFound(c, missing.Error())
		return
	}
	Fail(c, err)
}

func RegisterHTTPFailures(r *gin.Engine) {
	r.HandleMethodNotAllowed = true
	r.NoMethod(func(c *gin.Context) { Error(c, CodeMethodNotAllowed, "请求方法不支持") })
}
