package gen

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Martindeeepdark/go-start/pkg/httpx"
)

// GenerateSupportPackages 生成支持包（model, response）
func (g *DatabaseGenerator) GenerateSupportPackages() error {
	modulePath := getModulePath(g.config.Module)

	fmt.Println("📦 正在生成支持包...")

	// 1. internal/dal/model
	if err := g.generateDalModelPackage(modulePath); err != nil {
		return err
	}

	// 2. internal/model
	if err := g.generateModelPackage(modulePath); err != nil {
		return err
	}

	// 3. pkg/httpx/response
	if err := httpx.WriteGin(g.config.Output); err != nil {
		return err
	}

	fmt.Println("     ✓ 所有支持包创建成功")
	return nil
}

// generateDalModelPackage 生成 dal/model 包
func (g *DatabaseGenerator) generateDalModelPackage(modulePath string) error {
	outputDir := filepath.Join(g.config.Output, "internal", "dal", "model")
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}

	outputPath := filepath.Join(outputDir, "model.go")

	content := fmt.Sprintf(`package model

// 通用数据模型
// 这个包导出生成的模型，供其他层使用
`)

	if err := os.WriteFile(outputPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("写入 dal/model.go 失败: %w", err)
	}

	return nil
}

// generateModelPackage 生成 internal/model 包
func (g *DatabaseGenerator) generateModelPackage(modulePath string) error {
	outputDir := filepath.Join(g.config.Output, "internal", "model")
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}

	outputPath := filepath.Join(outputDir, "common.go")

	content := `package model

import (
	"time"
)

// Response 通用响应结构
type Response struct {
	Code    int         ` + "`json:\"code\"`" + `
	Message string      ` + "`json:\"message\"`" + `
	Data    interface{} ` + "`json:\"data\"`" + `
 TraceID string ` + "`json:\"trace_id\"`" + `
}

// PageRequest 分页请求
type PageRequest struct {
	Page     int ` + "`json:\"page\" form:\"page\"`" + `
	PageSize int ` + "`json:\"page_size\" form:\"page_size\"`" + `
}

// PageResponse 分页响应
type PageResponse struct {
	Total int64       ` + "`json:\"total\"`" + `
	List  interface{} ` + "`json:\"list\"`" + `
	Page  int         ` + "`json:\"page\"`" + `
	Size  int         ` + "`json:\"size\"`" + `
}

// BaseModel 基础模型
type BaseModel struct {
	ID        uint       ` + "`json:\"id\"`" + `
	CreatedAt time.Time  ` + "`json:\"created_at\"`" + `
	UpdatedAt time.Time  ` + "`json:\"updated_at\"`" + `
	DeletedAt *time.Time ` + "`json:\"deleted_at,omitempty\"`" + `
}
`

	if err := os.WriteFile(outputPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("写入 common.go 失败: %w", err)
	}

	return nil
}
