package gen

import (
	"fmt"
	"os"
)

// The legacy generator rewrites whole application layers, including service
// implementations. Never use an existing project as its scratch directory.
func CheckOutput(dir string) error {
	if dir == "" {
		return fmt.Errorf("请指定空的输出目录")
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s 必须是普通目录", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("gen db 会重写业务代码，目标 %s 非空，请用 --output 指向新目录后审查差异", dir)
	}
	return nil
}
