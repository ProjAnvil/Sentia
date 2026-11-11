// fileread.go：仓库文件读取器——MCP 工具与 Web 文件 API 共用的唯一文件
// 内容读取入口。提供路径穿越与符号链接逃逸防护、前 8KB NUL 二进制探测、
// 10MB 硬上限、1MB 全文截断、行窗口读取与扩展名→语言白名单映射。
package sense

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// 大小与探测阈值（字节）。
const (
	maxFullBytes     = 1 << 20  // 1MB：全文件模式内容上限，超出截断
	maxFileBytes     = 10 << 20 // 10MB：硬上限，直接拒绝
	binaryProbeBytes = 8 << 10  // 8KB：NUL 字节二进制探测窗口
)

// 文件读取哨兵错误：调用方以 errors.Is 判别。
var (
	ErrTraversal = errors.New("sense: path escapes repository root (traversal or symlink escape)")
	ErrBinary    = errors.New("sense: binary file")
	ErrTooLarge  = errors.New("sense: file exceeds 10MB limit")
)

// FileContent 是一次读取的结果。Size 记录真实文件大小；窗口模式下
// Offset/Limit 回显请求参数，TotalLines 始终为全文件行数。json 标签供
// MCP 工具与文件 API 直接序列化（snake_case，面向 AI 客户端）。
type FileContent struct {
	Path       string `json:"path"`
	Content    string `json:"content"`
	Language   string `json:"language"`
	Size       int64  `json:"size"`
	Truncated  bool   `json:"truncated"`
	TotalLines int    `json:"total_lines"`
	Offset     int    `json:"offset"`
	Limit      int    `json:"limit"`
}

// LineWindow 是行窗口请求：Offset 为 0 基行号，Limit 为行数。
// 零值（Limit<=0）表示全文件模式。
type LineWindow struct {
	Offset int
	Limit  int
}

// langByExt 是扩展名→语言白名单，白名单之外返回空串；yml 归并为 yaml。
var langByExt = map[string]string{
	"go": "go", "ts": "ts", "tsx": "tsx", "vue": "vue", "sql": "sql",
	"yaml": "yaml", "yml": "yaml", "json": "json", "md": "md", "java": "java",
	"py": "py", "rs": "rs", "sh": "sh", "js": "js", "css": "css",
	"html": "html", "xml": "xml", "proto": "proto", "toml": "toml",
}

// DetectLanguage 将扩展名映射为白名单语言标识；接受带点或不带点、
// 大小写不敏感的输入，未知扩展名返回空串。
func DetectLanguage(ext string) string {
	return langByExt[strings.ToLower(strings.TrimPrefix(ext, "."))]
}

// ReadRepoFile 读取 root 仓库内 relPath 指向的文件。
// 安全防护：绝对路径与 Clean 后越界的相对路径前置拒绝；拼接结果经
// EvalSymlinks 解析后必须仍位于 root 内（防符号链接逃逸）。
// 内容策略：先探测前 8KB 是否含 NUL 字节（ErrBinary）；超过 10MB 直接
// 拒绝（ErrTooLarge）；全文件模式下 1MB–10MB 截断为前 1MB 并置
// Truncated；行窗口模式（win.Limit>0）Content 仅含窗口行。
func ReadRepoFile(root, relPath string, win LineWindow) (FileContent, error) {
	// 前置拒绝：绝对路径与 Clean 后逃出 root 的相对路径。
	if filepath.IsAbs(relPath) {
		return FileContent{}, ErrTraversal
	}
	clean := filepath.Clean(relPath)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return FileContent{}, ErrTraversal
	}
	// 符号链接解析：root 与目标都取真实路径后再做包含校验。
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return FileContent{}, err
	}
	real, err := filepath.EvalSymlinks(filepath.Join(rootReal, clean))
	if err != nil {
		return FileContent{}, err
	}
	if real != rootReal && !strings.HasPrefix(real, rootReal+string(filepath.Separator)) {
		return FileContent{}, ErrTraversal
	}
	// 大小硬上限与内容读取（此处已保证 ≤10MB）。
	fi, err := os.Stat(real)
	if err != nil {
		return FileContent{}, err
	}
	if fi.Size() > maxFileBytes {
		return FileContent{}, ErrTooLarge
	}
	data, err := os.ReadFile(real)
	if err != nil {
		return FileContent{}, err
	}
	// 前 8KB 探 NUL 判二进制。
	probe := data
	if len(probe) > binaryProbeBytes {
		probe = probe[:binaryProbeBytes]
	}
	if bytes.IndexByte(probe, 0) >= 0 {
		return FileContent{}, ErrBinary
	}
	lines := splitLines(data)
	fc := FileContent{
		Path:       clean,
		Language:   DetectLanguage(filepath.Ext(clean)),
		Size:       fi.Size(),
		TotalLines: len(lines),
	}
	if win.Limit > 0 {
		// 行窗口模式：仅取窗口行，负 Offset 与越界端点收敛到文件范围。
		fc.Offset, fc.Limit = win.Offset, win.Limit
		start := max(win.Offset, 0)
		end := len(lines)
		if win.Limit < end-start {
			end = start + win.Limit
		}
		if start < end {
			fc.Content = strings.Join(lines[start:end], "\n")
		}
		return fc, nil
	}
	// 全文件模式：1MB–10MB 截断为前 1MB。
	if len(data) > maxFullBytes {
		fc.Content = string(data[:maxFullBytes])
		fc.Truncated = true
	} else {
		fc.Content = string(data)
	}
	return fc, nil
}

// splitLines 按 \n 切分并去掉末尾换行产生的空尾元素；空文件返回 nil。
func splitLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	lines := strings.Split(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
