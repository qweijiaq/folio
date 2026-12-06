package handlers

import "mime"

// staticMIMETypes 补齐 Go 标准库与 Alpine mime.types 都缺的扩展名。
// 缺 .webmanifest 时 mime.TypeByExtension 返回空串，http.ServeContent 会退化成
// 内容嗅探——在当时能跑，但浏览器拿到的 Content-Type 不稳定，PWA 安装提示
// 会因此不出现（规范要求 application/manifest+json）。
var staticMIMETypes = map[string]string{
	".webmanifest": "application/manifest+json",
	// 少数精简镜像的 mime.types 缺 .ico，补上避免回落成 octet-stream。
	".ico":   "image/x-icon",
	".json":  "application/json",
	".svg":   "image/svg+xml",
	".woff2": "font/woff2",
}

// EnsureStaticMIMETypes 在进程启动时注册上表。mime 包是全局表且并发安全，
// 只需在 HTTP 服务开始前调用一次；重复调用幂等。
func EnsureStaticMIMETypes() {
	for ext, typ := range staticMIMETypes {
		_ = mime.AddExtensionType(ext, typ)
	}
}
