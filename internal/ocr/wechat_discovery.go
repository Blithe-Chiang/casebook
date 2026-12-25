package ocr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const (
	wechatFamilyWeixin4 = "weixin4"
	wechatFamilyWeChat3 = "wechat3"
)

type wechatRuntimeRoot struct {
	family string
	path   string
}

type wechatEnvironment struct {
	AppData           string
	ProgramFiles      string
	ProgramFilesX86   string
	LocalAppData      string
	ExtraRuntimeRoots []wechatRuntimeRoot
}

type wechatInstall struct {
	Family         string
	ProductName    string
	PluginVersion  string
	RuntimeVersion string
	OCRPath        string
	RuntimeDir     string
}

func (install wechatInstall) displayVersion() string {
	return fmt.Sprintf("%s %s · OCR %s", install.ProductName, trimVersion(install.RuntimeVersion), install.PluginVersion)
}

type namedFile struct {
	path    string
	version string
}

func discoverWeChat(environment wechatEnvironment) (wechatInstall, error) {
	var pluginMissing, runtimeMissing bool
	for _, family := range []string{wechatFamilyWeixin4, wechatFamilyWeChat3} {
		plugin, ok := discoverPlugin(environment, family)
		if !ok {
			pluginMissing = true
			continue
		}
		runtime, ok := discoverRuntime(environment, family)
		if !ok {
			runtimeMissing = true
			continue
		}
		product := "微信 3.x"
		if family == wechatFamilyWeixin4 {
			product = "Weixin 4.x"
		}
		return wechatInstall{
			Family:         family,
			ProductName:    product,
			PluginVersion:  plugin.version,
			RuntimeVersion: runtime.version,
			OCRPath:        plugin.path,
			RuntimeDir:     filepath.Dir(runtime.path),
		}, nil
	}
	if pluginMissing && runtimeMissing {
		return wechatInstall{}, errors.New("未检测到已安装的微信 OCR 插件和运行组件")
	}
	if pluginMissing {
		return wechatInstall{}, errors.New("未检测到已安装的微信 OCR 插件")
	}
	return wechatInstall{}, errors.New("检测到微信 OCR 插件，但未找到微信运行目录")
}

func discoverPlugin(environment wechatEnvironment, family string) (namedFile, bool) {
	target := "WeChatOCR.exe"
	var roots []string
	switch family {
	case wechatFamilyWeixin4:
		target = "wxocr.dll"
		roots = []string{
			joinIfBase(environment.AppData, "Tencent", "xwechat", "XPlugin", "plugins", "WeChatOcr"),
			joinIfBase(environment.AppData, "Tencent", "Weixin", "XPlugin", "plugins", "WeChatOcr"),
		}
	case wechatFamilyWeChat3:
		roots = []string{
			joinIfBase(environment.AppData, "Tencent", "WeChat", "XPlugin", "Plugins", "WeChatOCR"),
		}
	}
	var found []namedFile
	for _, root := range uniquePaths(roots) {
		for _, path := range findNamedFiles(root, target, 5) {
			if !regularFile(path) {
				continue
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				continue
			}
			version := firstVersionSegment(relative)
			if version == "" {
				version = filepath.Base(filepath.Dir(path))
			}
			found = append(found, namedFile{path: path, version: version})
		}
	}
	return newestFile(found)
}

func discoverRuntime(environment wechatEnvironment, family string) (namedFile, bool) {
	var roots []string
	switch family {
	case wechatFamilyWeixin4:
		roots = []string{
			joinIfBase(environment.ProgramFiles, "Tencent", "Weixin"),
			joinIfBase(environment.ProgramFilesX86, "Tencent", "Weixin"),
			joinIfBase(environment.LocalAppData, "Tencent", "Weixin"),
			joinIfBase(environment.LocalAppData, "Programs", "Tencent", "Weixin"),
		}
	case wechatFamilyWeChat3:
		roots = []string{
			joinIfBase(environment.ProgramFilesX86, "Tencent", "WeChat"),
			joinIfBase(environment.ProgramFiles, "Tencent", "WeChat"),
			joinIfBase(environment.LocalAppData, "Tencent", "WeChat"),
			joinIfBase(environment.LocalAppData, "Programs", "Tencent", "WeChat"),
		}
	}
	for _, extra := range environment.ExtraRuntimeRoots {
		if extra.family == family && strings.TrimSpace(extra.path) != "" {
			roots = append(roots, extra.path)
		}
	}
	var found []namedFile
	for _, root := range uniquePaths(roots) {
		for _, path := range findNamedFiles(root, "mmmojo_64.dll", 4) {
			if !regularFile(path) {
				continue
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				continue
			}
			version := firstVersionSegment(relative)
			if version == "" {
				version = filepath.Base(root)
			}
			version = trimVersion(version)
			if version == "" || version == "." {
				version = "installed"
			}
			found = append(found, namedFile{path: path, version: version})
		}
	}
	return newestFile(found)
}

func newestFile(files []namedFile) (namedFile, bool) {
	if len(files) == 0 {
		return namedFile{}, false
	}
	sort.SliceStable(files, func(i, j int) bool {
		comparison := compareVersion(files[i].version, files[j].version)
		if comparison == 0 {
			return files[i].path < files[j].path
		}
		return comparison > 0
	})
	return files[0], true
}

func firstVersionSegment(relative string) string {
	for _, part := range strings.Split(filepath.ToSlash(relative), "/") {
		clean := trimVersion(part)
		if clean != "" && strings.IndexFunc(clean, unicode.IsDigit) >= 0 {
			return clean
		}
	}
	return ""
}

func trimVersion(value string) string {
	return strings.Trim(strings.TrimSpace(value), "[]{}() ")
}

func compareVersion(left, right string) int {
	leftParts := versionNumbers(left)
	rightParts := versionNumbers(right)
	length := max(len(leftParts), len(rightParts))
	for index := range length {
		var leftValue, rightValue int
		if index < len(leftParts) {
			leftValue = leftParts[index]
		}
		if index < len(rightParts) {
			rightValue = rightParts[index]
		}
		if leftValue < rightValue {
			return -1
		}
		if leftValue > rightValue {
			return 1
		}
	}
	return 0
}

func versionNumbers(value string) []int {
	var result []int
	start := -1
	for index, character := range value {
		if character >= '0' && character <= '9' {
			if start < 0 {
				start = index
			}
			continue
		}
		if start >= 0 {
			number, _ := strconv.Atoi(value[start:index])
			result = append(result, number)
			start = -1
		}
	}
	if start >= 0 {
		number, _ := strconv.Atoi(value[start:])
		result = append(result, number)
	}
	return result
}

func findNamedFiles(root, target string, maxDepth int) []string {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	var result []string
	var walk func(string, int)
	walk = func(directory string, depth int) {
		entries, err := os.ReadDir(directory)
		if err != nil {
			return
		}
		for _, entry := range entries {
			path := filepath.Join(directory, entry.Name())
			if entry.IsDir() {
				if depth < maxDepth {
					walk(path, depth+1)
				}
				continue
			}
			if strings.EqualFold(entry.Name(), target) {
				result = append(result, path)
			}
		}
	}
	walk(root, 0)
	return result
}

func joinIfBase(base string, parts ...string) string {
	if strings.TrimSpace(base) == "" {
		return ""
	}
	values := append([]string{base}, parts...)
	return filepath.Join(values...)
}

func uniquePaths(paths []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		clean := filepath.Clean(path)
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, clean)
	}
	return result
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
