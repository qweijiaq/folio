package handlers

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// demoBootSeconds 返回 Mock 模式「从命令到 health 通过」的实测秒数。
// 这个数字只有在服务起来之后才知道，所以不能在启动时读死环境变量：
// dev-mock.sh 在 health 探活通过后把它写进一个小文件，这里按请求懒读。
// 非 demo 恒为 0（正式站不展示任何启动耗时）；文件缺失时回退配置里的环境变量值。
func (a *API) demoBootSeconds() int {
	if !a.Cfg.Demo {
		return 0
	}
	for _, path := range demoBootFiles() {
		if raw, err := os.ReadFile(path); err == nil {
			if value, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && value >= 0 {
				return value
			}
		}
	}
	return a.Cfg.DemoBootSeconds
}

// demoBootFiles 按优先级给出候选路径：环境变量显式指定优先；否则同时尝试
// 「当前目录 .run」与「上一级 .run」——脚本在仓库根写，Go 的 cwd 常在 server/，
// 两边都要能读到同一个文件，不能因为工作目录不同而永远显示 0。
func demoBootFiles() []string {
	if path := strings.TrimSpace(os.Getenv("FOLIO_DEMO_BOOT_FILE")); path != "" {
		return []string{path}
	}
	return []string{
		filepath.Join(".run", "demo-boot"),
		filepath.Join("..", ".run", "demo-boot"),
	}
}
