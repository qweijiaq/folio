package handlers

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// minCompressSize 是压缩阈值：小于 1KB 的响应套上 gzip 头反而更大，
// 而文本类响应动辄几十 KB，从这里往上几乎都是净收益。
const minCompressSize = 1024

// immutableAssets 是前端构建产物的缓存策略：文件名带 contenthash，
// 同一个 URL 的字节永不变，可以放心让浏览器缓存一年。
const immutableAssets = "public, max-age=31536000, immutable"

// skipCompressPath 里的路径不能压缩：WebSocket 升级后的帧不是 HTTP 响应体，
// SSE 需要逐条 flush，压缩缓冲会把流式回答憋成一次性返回。
func skipCompressPath(path string) bool {
	return strings.HasPrefix(path, "/api/ws") || strings.HasPrefix(path, "/api/ai/ask/stream")
}

// acceptsGzip 只认显式的 gzip 声明，并尊重 q=0（明确拒绝）。
func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		token := strings.TrimSpace(strings.ToLower(part))
		if token == "" {
			continue
		}
		if idx := strings.Index(token, ";"); idx >= 0 {
			if strings.Contains(token[idx:], "q=0") {
				continue
			}
			token = strings.TrimSpace(token[:idx])
		}
		if token == "gzip" || token == "x-gzip" {
			return true
		}
	}
	return false
}

// compressibleType 判定 Content-Type 是否值得压缩。纯文本类才有收益，
// 图片、字体、视频已经是压缩格式，再压只会浪费 CPU。
func compressibleType(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	if strings.HasPrefix(ct, "text/") {
		return true
	}
	switch ct {
	case "application/json", "application/javascript", "application/x-javascript", "image/svg+xml":
		return true
	}
	return false
}

// appendVary 追加而不是覆盖 Vary：CORS 中间件也会往这里写 Origin。
func appendVary(h http.Header, value string) {
	for _, existing := range h.Values("Vary") {
		for _, item := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(item), value) {
				return
			}
		}
	}
	h.Add("Vary", value)
}

// Gzip 在响应写出前按 Content-Type 惰性决定是否压缩文本响应。
// 实现上先缓冲至阈值，避免为了判断体积而提前 flush 头。
func Gzip() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Range 请求要的是原字节目录分段，压缩会破坏 Content-Range 语义。
		if !acceptsGzip(c.GetHeader("Accept-Encoding")) || skipCompressPath(c.Request.URL.Path) ||
			c.GetHeader("Range") != "" {
			c.Next()
			return
		}
		w := &gzipResponseWriter{ResponseWriter: c.Writer}
		// Vary 提前写：即便是小响应不压缩，也必须告诉缓存同 URL 有两种编码形态。
		appendVary(w.Header(), "Accept-Encoding")
		c.Writer = w
		defer w.finish()
		c.Next()
	}
}

// gzipResponseWriter 惰性包一层 gzip.Writer：只有确认要压缩时才创建，
// 且必须在 handler 返回、缓冲清空之后才 Close（defer 在中间件里）。
type gzipResponseWriter struct {
	gin.ResponseWriter
	buf      bytes.Buffer
	gz       *gzip.Writer
	decided  bool
	compress bool
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	w.ResponseWriter.WriteHeader(code)
}

// WriteHeaderNow 被 gin 的 AbortWithStatus 与无正文响应调用：
// 头一旦发出去就不能再改 Content-Encoding，所以先按已缓冲的字节定案。
func (w *gzipResponseWriter) WriteHeaderNow() {
	if !w.decided {
		w.resolve(w.buf.Len() >= minCompressSize)
	}
	w.ResponseWriter.WriteHeaderNow()
}

func (w *gzipResponseWriter) Write(b []byte) (int, error) {
	if w.decided {
		if w.compress {
			return w.gz.Write(b)
		}
		return w.ResponseWriter.Write(b)
	}
	// 声明了 Content-Length 的响应可以提前定案，省掉一段缓冲。
	if declaredLength(w.Header()) >= minCompressSize || w.buf.Len()+len(b) >= minCompressSize {
		w.resolve(true)
		if w.compress {
			return w.gz.Write(b)
		}
		return w.ResponseWriter.Write(b)
	}
	w.buf.Write(b)
	return len(b), nil
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

// Flush 透传给底层连接，已压缩时先把 gzip 缓冲吐出；未定案的小响应直接按原样发出。
func (w *gzipResponseWriter) Flush() {
	if !w.decided {
		w.resolve(false)
	}
	w.drain()
	if w.compress && w.gz != nil {
		_ = w.gz.Flush()
	}
	w.ResponseWriter.Flush()
}

// resolve 一次性定案：压缩则写出 Content-Encoding 并冲掉已缓冲字节。
func (w *gzipResponseWriter) resolve(compress bool) {
	w.decided = true
	h := w.Header()
	if h.Get("Content-Encoding") != "" {
		// 上游已经编码（例如预压缩文件），不能再套一层。
		compress = false
	}
	w.compress = compress && compressibleType(h.Get("Content-Type"))
	appendVary(h, "Accept-Encoding")
	if !w.compress {
		// 放弃压缩：已经缓冲的字节必须原样补发，否则正文会丢。
		w.drain()
		return
	}
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	// 压缩后的字节与原文不是同一实体，强 ETag 必须降级为弱校验，
	// 否则中间缓存会把同一个 ETag 关联到两种不同表示。
	if etag := h.Get("ETag"); etag != "" && !strings.HasPrefix(etag, "W/") {
		h.Set("ETag", "W/"+etag)
	}
	w.gz = gzip.NewWriter(w.ResponseWriter)
	w.drain()
}

// drain 把尚未压缩的缓冲原样写给客户端。
func (w *gzipResponseWriter) drain() {
	if w.buf.Len() == 0 {
		return
	}
	if w.compress && w.gz != nil {
		_, _ = w.gz.Write(w.buf.Bytes())
	} else {
		_, _ = w.ResponseWriter.Write(w.buf.Bytes())
	}
	w.buf.Reset()
}

// finish 在 handler 返回后收尾：补发缓冲、关闭 gzip 页脚。
func (w *gzipResponseWriter) finish() {
	if !w.decided {
		w.resolve(false)
	}
	w.drain()
	if w.gz != nil {
		_ = w.gz.Close()
	}
}

func declaredLength(h http.Header) int {
	raw := strings.TrimSpace(h.Get("Content-Length"))
	if raw == "" {
		return -1
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return -1
	}
	return n
}

// StaticAssets 提供 /assets 下的前端构建产物：文件名带 contenthash，
// 因此可以给一年的 immutable 缓存；缺失文件仍返回 404，不落进 SPA 兜底。
func StaticAssets(dir string) gin.HandlerFunc {
	fs := http.FileServer(http.Dir(dir))
	return func(c *gin.Context) {
		rel := filepath.Clean("/" + c.Param("filepath"))
		full := filepath.Join(dir, rel)
		if full != dir && !strings.HasPrefix(full, dir+string(filepath.Separator)) {
			c.Status(http.StatusNotFound)
			return
		}
		if info, err := os.Stat(full); err != nil || info.IsDir() {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", immutableAssets)
		// FileServer 以 URL.Path 定位文件，这里去掉 /assets 前缀再交给它。
		c.Request.URL.Path = rel
		fs.ServeHTTP(c.Writer, c.Request)
	}
}
