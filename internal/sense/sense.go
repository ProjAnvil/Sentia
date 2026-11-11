// Package sense is the Sentia native perception engine (M1, dependency-free Go):
// it produces structured analysis documents from the repository file index (the four KB artifacts: README / SUMMARY / ARCHITECTURE / FILE_INDEX,
// format following SCV outputs). The vector index is generated alongside via store.IndexEntity.
package sense

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"sentia/internal/model"
)

// KBDocs is the four-piece set produced by perception.
func KBDocs(repo *model.Repo, files []model.RepoFile) map[string]string {
	return map[string]string{
		"README":       readme(repo, files),
		"SUMMARY":      summary(repo, files),
		"ARCHITECTURE": architecture(repo, files),
		"FILE_INDEX":   fileIndex(files),
	}
}

func extLang(ext string) string {
	switch ext {
	case ".go":
		return "Go"
	case ".py":
		return "Python"
	case ".java":
		return "Java"
	case ".ts", ".tsx":
		return "TypeScript"
	case ".js", ".jsx", ".vue":
		return "JavaScript"
	case ".sql":
		return "SQL"
	case ".md":
		return "Markdown"
	default:
		return "其他"
	}
}

func stats(files []model.RepoFile) (totalSize int64, byLang map[string]int, byDir map[string]int) {
	byLang = map[string]int{}
	byDir = map[string]int{}
	for _, f := range files {
		totalSize += f.Size
		ext := strings.ToLower(path.Ext(f.Path))
		byLang[extLang(ext)]++
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = "(根目录)"
		}
		byDir[dir]++
	}
	return
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return keys
}

func readme(repo *model.Repo, files []model.RepoFile) string {
	totalSize, byLang, _ := stats(files)
	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s\n\n", repo.Name)
	fmt.Fprintf(&sb, "%s\n\n", repo.Description)
	fmt.Fprintf(&sb, "- 文件总数：%d\n", len(files))
	fmt.Fprintf(&sb, "- 总体积：%.1f KB\n", float64(totalSize)/1024)
	fmt.Fprintf(&sb, "- 默认分支：%s\n\n", repo.DefaultBranch)
	sb.WriteString("## 语言构成\n\n")
	for _, lang := range sortedKeys(byLang) {
		fmt.Fprintf(&sb, "- %s：%d 个文件\n", lang, byLang[lang])
	}
	return sb.String()
}

func summary(repo *model.Repo, files []model.RepoFile) string {
	_, _, byDir := stats(files)
	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s 结构摘要\n\n", repo.Name)
	sb.WriteString("## 目录概览\n\n")
	for _, dir := range sortedKeys(byDir) {
		fmt.Fprintf(&sb, "- `%s`：%d 个文件\n", dir, byDir[dir])
	}
	return sb.String()
}

var entryNames = map[string]bool{
	"main.go": true, "index.ts": true, "index.js": true, "main.py": true,
	"app.py": true, "server.go": true, "cmd": true,
}

func architecture(repo *model.Repo, files []model.RepoFile) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s 架构推断\n\n", repo.Name)
	entries := []string{}
	modules := []string{}
	for _, f := range files {
		base := path.Base(f.Path)
		if entryNames[base] || entryNames[path.Dir(f.Path)] {
			entries = append(entries, f.Path)
		}
		if base == "go.mod" || base == "package.json" || base == "pom.xml" || base == "requirements.txt" {
			modules = append(modules, f.Path)
		}
	}
	sb.WriteString("## 入口推断\n\n")
	if len(entries) == 0 {
		sb.WriteString("（未发现明显入口文件）\n")
	}
	for _, e := range entries {
		fmt.Fprintf(&sb, "- `%s`\n", e)
	}
	sb.WriteString("\n## 模块清单\n\n")
	if len(modules) == 0 {
		sb.WriteString("（未发现模块清单文件）\n")
	}
	for _, m := range modules {
		fmt.Fprintf(&sb, "- `%s`\n", m)
	}
	fmt.Fprintf(&sb, "\n## 分层建议\n\n基于目录结构：%s\n", strings.Join(head(sortedKeys(dirsOf(files)), 8), " / "))
	return sb.String()
}

func dirsOf(files []model.RepoFile) map[string]int {
	m := map[string]int{}
	for _, f := range files {
		dir := path.Dir(f.Path)
		if dir != "." {
			parts := strings.Split(dir, "/")
			m[parts[0]]++
		}
	}
	return m
}

func head(list []string, n int) []string {
	if len(list) > n {
		return list[:n]
	}
	return list
}

func fileIndex(files []model.RepoFile) string {
	var sb strings.Builder
	sb.WriteString("# 文件索引\n\n")
	for _, f := range files {
		fmt.Fprintf(&sb, "- `%s`（%d bytes）\n", f.Path, f.Size)
	}
	return sb.String()
}
