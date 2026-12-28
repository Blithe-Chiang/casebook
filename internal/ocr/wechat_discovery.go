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
	source string
}

type wechatEnvironment struct {
	AppData           string
	ProgramData       string
	ProgramFiles      string
	ProgramFilesX86   string
	LocalAppData      string
	ExtraRuntimeRoots []wechatRuntimeRoot
	ShortcutResolver  func(string) (string, error)
}

type wechatInstall struct {
	Family         string
	ProductName    string
	PluginVersion  string
	RuntimeVersion string
	OCRPath        string
	ModelDir       string
	RuntimeDir     string
	Source         string
	Custom         bool
}

func (install wechatInstall) displayVersion() string {
	if install.Custom {
		label := strings.TrimSpace(install.PluginVersion)
		if label == "" {
			label = "兼容包"
		}
		return fmt.Sprintf("%s · %s", install.ProductName, label)
	}
	return fmt.Sprintf("%s %s · OCR %s", install.ProductName, trimVersion(install.RuntimeVersion), install.PluginVersion)
}

type namedFile struct {
	path    string
	version string
}

type runtimeCandidate struct {
	namedFile
	source string
}

type wechatLocation struct {
	Input     string
	Target    string
	Family    string
	Root      string
	Source    string
	Shortcut  bool
	Directory bool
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
			Source:         runtime.source,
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

func discoverWeChatAt(environment wechatEnvironment, rawPath string) (wechatInstall, error) {
	if install, matched, err := discoverCustomWeChatOCRAt(environment, rawPath); matched {
		return install, err
	}
	return discoverInstalledWeChatAt(environment, rawPath)
}

func discoverInstalledWeChatAt(environment wechatEnvironment, rawPath string) (wechatInstall, error) {
	location, err := resolveWeChatLocation(rawPath, environment.ShortcutResolver)
	if err != nil {
		return wechatInstall{}, err
	}
	families := []string{location.Family}
	if location.Family == "" {
		families = []string{wechatFamilyWeixin4, wechatFamilyWeChat3}
	}
	var pluginMissing, runtimeMissing bool
	for _, family := range families {
		plugin, ok := discoverPlugin(environment, family)
		if !ok {
			pluginMissing = true
			continue
		}
		runtime, ok := discoverRuntimeInRoots(environment, family, []wechatRuntimeRoot{{
			family: family,
			path:   location.Root,
			source: location.Source,
		}})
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
			Source:         location.Source,
		}, nil
	}
	if pluginMissing && runtimeMissing {
		return wechatInstall{}, errors.New("指定位置不是可用的微信安装：未找到 OCR 插件和运行组件")
	}
	if pluginMissing {
		return wechatInstall{}, errors.New("已找到微信运行目录，但未检测到对应的微信 OCR 插件")
	}
	return wechatInstall{}, errors.New("检测到微信 OCR 插件，但指定位置没有微信运行组件")
}

func discoverCustomWeChatOCRAt(environment wechatEnvironment, rawPath string) (wechatInstall, bool, error) {
	input := cleanInputPath(rawPath)
	if input == "" {
		return wechatInstall{}, false, nil
	}
	target := input
	shortcut := false
	if strings.EqualFold(filepath.Ext(target), ".lnk") {
		if environment.ShortcutResolver == nil {
			return wechatInstall{}, false, nil
		}
		resolved, err := environment.ShortcutResolver(target)
		if err != nil {
			return wechatInstall{}, false, nil
		}
		target = cleanInputPath(resolved)
		if target == "" {
			return wechatInstall{}, false, nil
		}
		shortcut = true
	}
	info, err := os.Stat(target)
	if err != nil {
		return wechatInstall{}, false, nil
	}
	selectedDir := ""
	exePath := ""
	switch {
	case info.IsDir():
		selectedDir = target
		exePath = findWeChatOCRExecutable(target)
	case info.Mode().IsRegular() && strings.EqualFold(filepath.Base(target), "WeChatOCR.exe"):
		exePath = target
	default:
		return wechatInstall{}, false, nil
	}
	if exePath == "" {
		return wechatInstall{}, false, nil
	}
	source := "自定义 OCR 运行包"
	if shortcut {
		source = "自定义 OCR 运行包（快捷方式）"
	}
	install, err := buildCustomWeChatInstall(environment, exePath, selectedDir, source)
	return install, true, err
}

func findWeChatOCRExecutable(root string) string {
	for _, candidate := range []string{
		filepath.Join(root, "WeChatOCR.exe"),
		filepath.Join(root, "WeChatOCR", "WeChatOCR.exe"),
	} {
		if regularFile(candidate) {
			return candidate
		}
	}
	candidates := findNamedFiles(root, "WeChatOCR.exe", 2)
	sort.SliceStable(candidates, func(i, j int) bool {
		left, leftErr := os.Stat(candidates[i])
		right, rightErr := os.Stat(candidates[j])
		if leftErr == nil && rightErr == nil && !left.ModTime().Equal(right.ModTime()) {
			return left.ModTime().After(right.ModTime())
		}
		return candidates[i] > candidates[j]
	})
	for _, candidate := range candidates {
		if regularFile(candidate) {
			return candidate
		}
	}
	return ""
}

type modelDirectoryState int

const (
	modelDirectoryMissing modelDirectoryState = iota
	modelDirectoryEmpty
	modelDirectoryReady
)

func buildCustomWeChatInstall(
	environment wechatEnvironment,
	exePath string,
	selectedDir string,
	source string,
) (wechatInstall, error) {
	exeDir := filepath.Dir(exePath)
	modelDir, modelState := inspectWeChatModelDir(exeDir)
	switch modelState {
	case modelDirectoryMissing:
		return wechatInstall{}, errors.New("自定义微信 OCR 缺少 Model 模型目录：" + exeDir)
	case modelDirectoryEmpty:
		return wechatInstall{}, errors.New("自定义微信 OCR 的 Model 模型目录为空：" + modelDir)
	}

	runtimeDir := findCustomWeChatRuntimeDir(exeDir, selectedDir)
	runtimeVersion := "兼容包"
	if runtimeDir == "" {
		runtime, ok := discoverRuntime(environment, wechatFamilyWeChat3)
		if !ok {
			return wechatInstall{}, errors.New("自定义微信 OCR 缺少 mmmojo_64.dll，且未检测到本机微信 3.x 运行组件")
		}
		runtimeDir = filepath.Dir(runtime.path)
		runtimeVersion = runtime.version
		source += "；复用本机微信运行组件"
	}

	bundleDir := selectedDir
	if bundleDir == "" {
		bundleDir = exeDir
	}
	label := filepath.Base(filepath.Clean(bundleDir))
	if label == "." || label == "" || label == string(filepath.Separator) {
		label = "兼容包"
	}
	return wechatInstall{
		Family:         wechatFamilyWeChat3,
		ProductName:    "自定义微信 OCR",
		PluginVersion:  label,
		RuntimeVersion: runtimeVersion,
		OCRPath:        exePath,
		ModelDir:       modelDir,
		RuntimeDir:     runtimeDir,
		Source:         source,
		Custom:         true,
	}, nil
}

func inspectWeChatModelDir(exeDir string) (string, modelDirectoryState) {
	entries, err := os.ReadDir(exeDir)
	if err != nil {
		return "", modelDirectoryMissing
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.EqualFold(entry.Name(), "Model") {
			continue
		}
		modelDir := filepath.Join(exeDir, entry.Name())
		if directoryHasRegularFile(modelDir, 3) {
			return modelDir, modelDirectoryReady
		}
		return modelDir, modelDirectoryEmpty
	}
	return "", modelDirectoryMissing
}

func directoryHasRegularFile(root string, maxDepth int) bool {
	found := false
	var walk func(string, int)
	walk = func(directory string, depth int) {
		if found {
			return
		}
		entries, err := os.ReadDir(directory)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if found {
				return
			}
			path := filepath.Join(directory, entry.Name())
			if entry.IsDir() {
				if depth < maxDepth {
					walk(path, depth+1)
				}
				continue
			}
			if entry.Type().IsRegular() {
				found = true
			}
		}
	}
	walk(root, 0)
	return found
}

func findCustomWeChatRuntimeDir(exeDir, selectedDir string) string {
	candidates := []string{exeDir, selectedDir}
	if strings.TrimSpace(selectedDir) == "" {
		candidates = append(candidates, filepath.Dir(exeDir))
	}
	for _, directory := range uniquePaths(candidates) {
		if regularFile(filepath.Join(directory, "mmmojo_64.dll")) {
			return directory
		}
	}
	return ""
}

func (install wechatInstall) customFingerprint() string {
	parts := []string{
		"exe=" + fileFingerprint(install.OCRPath),
		"runtime=" + fileFingerprint(filepath.Join(install.RuntimeDir, "mmmojo_64.dll")),
	}
	parts = append(parts, modelDirectoryFingerprint(install.ModelDir)...)
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

func fileFingerprint(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return filepath.Base(path) + ":missing"
	}
	return fmt.Sprintf("%s:%d:%d", filepath.Base(path), info.Size(), info.ModTime().UnixNano())
}

func modelDirectoryFingerprint(root string) []string {
	var parts []string
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		relative, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return nil
		}
		parts = append(parts, fmt.Sprintf(
			"model/%s:%d:%d",
			filepath.ToSlash(relative),
			info.Size(),
			info.ModTime().UnixNano(),
		))
		return nil
	})
	sort.Strings(parts)
	return parts
}

func resolveWeChatLocation(rawPath string, resolveShortcut func(string) (string, error)) (wechatLocation, error) {
	input := cleanInputPath(rawPath)
	if input == "" {
		return wechatLocation{}, errors.New("未提供微信位置")
	}
	location := wechatLocation{
		Input:  input,
		Target: input,
		Source: "手动指定",
	}
	if strings.EqualFold(filepath.Ext(input), ".lnk") {
		if resolveShortcut == nil {
			return wechatLocation{}, errors.New("当前环境无法解析 Windows 快捷方式")
		}
		target, err := resolveShortcut(input)
		if err != nil {
			return wechatLocation{}, fmt.Errorf("无法读取快捷方式目标：%w", err)
		}
		target = cleanInputPath(target)
		if target == "" {
			return wechatLocation{}, errors.New("快捷方式没有有效的目标路径")
		}
		location.Target = target
		location.Shortcut = true
		location.Source = "手动指定（快捷方式）"
	}
	info, err := os.Stat(location.Target)
	if err != nil {
		if os.IsNotExist(err) {
			return wechatLocation{}, fmt.Errorf("找不到指定位置：%s", location.Target)
		}
		return wechatLocation{}, fmt.Errorf("无法访问指定位置：%w", err)
	}
	if info.IsDir() {
		location.Directory = true
		location.Root = location.Target
		location.Family = inferWeChatFamilyFromDirectory(location.Root)
		return location, nil
	}
	if !info.Mode().IsRegular() {
		return wechatLocation{}, errors.New("指定位置不是微信程序或安装目录")
	}
	switch strings.ToLower(filepath.Base(location.Target)) {
	case "weixin.exe":
		location.Family = wechatFamilyWeixin4
	case "wechat.exe":
		location.Family = wechatFamilyWeChat3
	default:
		return wechatLocation{}, errors.New("请选择微信快捷方式、Weixin.exe、WeChat.exe 或微信安装目录")
	}
	location.Root = filepath.Dir(location.Target)
	return location, nil
}

func cleanInputPath(value string) string {
	value = strings.TrimPrefix(value, "\ufeff")
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"`)
	return strings.TrimSpace(value)
}

func inferWeChatFamilyFromDirectory(root string) string {
	if len(findNamedFiles(root, "Weixin.exe", 2)) > 0 {
		return wechatFamilyWeixin4
	}
	if len(findNamedFiles(root, "WeChat.exe", 2)) > 0 {
		return wechatFamilyWeChat3
	}
	clean := filepath.Clean(root)
	for _, part := range strings.FieldsFunc(clean, func(value rune) bool {
		return value == '/' || value == '\\'
	}) {
		lower := strings.ToLower(part)
		if lower == "xwechat" || strings.Contains(lower, "weixin") {
			return wechatFamilyWeixin4
		}
		if lower == "wechat" || strings.Contains(lower, "wechat") {
			return wechatFamilyWeChat3
		}
	}
	return ""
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
			joinIfBase(environment.AppData, "Tencent", "xwechat", "XPlugin", "plugins", "WeChatOCR"),
			joinIfBase(environment.AppData, "Tencent", "Weixin", "XPlugin", "plugins", "WeChatOCR"),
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

func discoverRuntime(environment wechatEnvironment, family string) (runtimeCandidate, bool) {
	var roots []wechatRuntimeRoot
	switch family {
	case wechatFamilyWeixin4:
		roots = []wechatRuntimeRoot{
			{family: family, path: joinIfBase(environment.ProgramFiles, "Tencent", "Weixin"), source: "默认安装目录"},
			{family: family, path: joinIfBase(environment.ProgramFilesX86, "Tencent", "Weixin"), source: "默认安装目录"},
			{family: family, path: joinIfBase(environment.LocalAppData, "Tencent", "Weixin"), source: "默认安装目录"},
			{family: family, path: joinIfBase(environment.LocalAppData, "Programs", "Tencent", "Weixin"), source: "默认安装目录"},
		}
	case wechatFamilyWeChat3:
		roots = []wechatRuntimeRoot{
			{family: family, path: joinIfBase(environment.ProgramFilesX86, "Tencent", "WeChat"), source: "默认安装目录"},
			{family: family, path: joinIfBase(environment.ProgramFiles, "Tencent", "WeChat"), source: "默认安装目录"},
			{family: family, path: joinIfBase(environment.LocalAppData, "Tencent", "WeChat"), source: "默认安装目录"},
			{family: family, path: joinIfBase(environment.LocalAppData, "Programs", "Tencent", "WeChat"), source: "默认安装目录"},
		}
	}
	for _, extra := range environment.ExtraRuntimeRoots {
		if extra.family == family && strings.TrimSpace(extra.path) != "" {
			roots = append(roots, extra)
		}
	}
	runtime, ok := discoverRuntimeInRoots(environment, family, roots)
	if !ok {
		return runtimeCandidate{}, false
	}
	return runtime, true
}

func discoverRuntimeInRoots(_ wechatEnvironment, family string, roots []wechatRuntimeRoot) (runtimeCandidate, bool) {
	var found []runtimeCandidate
	seen := map[string]bool{}
	for _, root := range roots {
		if root.family != family || strings.TrimSpace(root.path) == "" {
			continue
		}
		searchRoot := filepath.Clean(root.path)
		if info, err := os.Stat(searchRoot); err == nil && info.Mode().IsRegular() {
			searchRoot = filepath.Dir(searchRoot)
		}
		key := strings.ToLower(searchRoot)
		if seen[key] {
			continue
		}
		seen[key] = true
		for _, path := range findNamedFiles(searchRoot, "mmmojo_64.dll", 4) {
			if !regularFile(path) {
				continue
			}
			relative, err := filepath.Rel(searchRoot, path)
			if err != nil {
				continue
			}
			version := firstVersionSegment(relative)
			if version == "" {
				version = filepath.Base(searchRoot)
			}
			version = trimVersion(version)
			if version == "" || version == "." {
				version = "installed"
			}
			found = append(found, runtimeCandidate{
				namedFile: namedFile{path: path, version: version},
				source:    root.source,
			})
		}
	}
	if len(found) == 0 {
		return runtimeCandidate{}, false
	}
	sort.SliceStable(found, func(i, j int) bool {
		comparison := compareVersion(found[i].version, found[j].version)
		if comparison == 0 {
			return found[i].path < found[j].path
		}
		return comparison > 0
	})
	return found[0], true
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
	parts := strings.Split(filepath.ToSlash(relative), "/")
	if len(parts) > 1 {
		parts = parts[:len(parts)-1]
	} else {
		parts = nil
	}
	for _, part := range parts {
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
