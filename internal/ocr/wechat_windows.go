//go:build windows

package ocr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const wechatRecognitionTimeout = 45 * time.Second

var (
	wechatEnvironmentMu    sync.Mutex
	wechatEnvironmentAt    time.Time
	wechatEnvironmentCache wechatEnvironment
)

func baseWeChatEnvironment() wechatEnvironment {
	return wechatEnvironment{
		AppData:          os.Getenv("APPDATA"),
		ProgramData:      os.Getenv("ProgramData"),
		ProgramFiles:     os.Getenv("ProgramFiles"),
		ProgramFilesX86:  os.Getenv("ProgramFiles(x86)"),
		LocalAppData:     os.Getenv("LOCALAPPDATA"),
		ShortcutResolver: resolveWindowsShortcut,
	}
}

func currentWeChatEnvironment() wechatEnvironment {
	wechatEnvironmentMu.Lock()
	if time.Since(wechatEnvironmentAt) < 5*time.Second {
		cached := cloneWeChatEnvironment(wechatEnvironmentCache)
		wechatEnvironmentMu.Unlock()
		return cached
	}
	wechatEnvironmentMu.Unlock()

	environment := baseWeChatEnvironment()
	for _, path := range wechatProcessPaths() {
		addAutomaticWeChatLocation(&environment, path, "正在运行的微信进程")
	}
	for _, path := range registryAppPathCandidates() {
		addAutomaticWeChatLocation(&environment, path, "Windows App Paths")
	}
	for _, path := range registryUninstallCandidates() {
		addAutomaticWeChatLocation(&environment, path, "微信卸载信息")
	}
	for _, path := range registryProtocolCandidates() {
		addAutomaticWeChatLocation(&environment, path, "微信协议启动命令")
	}
	for _, path := range registryTencentCandidates() {
		addAutomaticWeChatLocation(&environment, path, "腾讯微信注册表信息")
	}
	if len(environment.ExtraRuntimeRoots) == 0 {
		for _, path := range startMenuWeChatShortcuts(environment) {
			addAutomaticWeChatLocation(&environment, path, "开始菜单快捷方式")
		}
	}
	wechatEnvironmentMu.Lock()
	wechatEnvironmentAt = time.Now()
	wechatEnvironmentCache = cloneWeChatEnvironment(environment)
	wechatEnvironmentMu.Unlock()
	return environment
}

func cloneWeChatEnvironment(value wechatEnvironment) wechatEnvironment {
	value.ExtraRuntimeRoots = append([]wechatRuntimeRoot(nil), value.ExtraRuntimeRoots...)
	return value
}

func addAutomaticWeChatLocation(environment *wechatEnvironment, rawPath, source string) {
	location, err := resolveWeChatLocation(rawPath, environment.ShortcutResolver)
	if err != nil {
		return
	}
	families := []string{location.Family}
	if location.Family == "" {
		families = []string{wechatFamilyWeixin4, wechatFamilyWeChat3}
	}
	for _, family := range families {
		environment.ExtraRuntimeRoots = append(environment.ExtraRuntimeRoots, wechatRuntimeRoot{
			family: family,
			path:   location.Root,
			source: source,
		})
	}
}

func registryViews() []uint32 {
	return []uint32{
		uint32(registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS) | registry.WOW64_64KEY,
		uint32(registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS) | registry.WOW64_32KEY,
	}
}

func registryStringValue(key registry.Key, name string) string {
	value, valueType, err := key.GetStringValue(name)
	if err != nil {
		return ""
	}
	if valueType == registry.EXPAND_SZ {
		if expanded, err := registry.ExpandString(value); err == nil {
			return expanded
		}
	}
	return value
}

func registryCandidates(keyPath string) []string {
	var result []string
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, access := range registryViews() {
			key, err := registry.OpenKey(root, keyPath, access)
			if err != nil {
				continue
			}
			collectRegistryStrings(key, 0, &result)
			_ = key.Close()
		}
	}
	return uniquePaths(result)
}

func collectRegistryStrings(key registry.Key, depth int, result *[]string) {
	names, _ := key.ReadValueNames(-1)
	for _, name := range names {
		if value := registryStringValue(key, name); strings.TrimSpace(value) != "" {
			*result = append(*result, value)
		}
	}
	if depth >= 2 {
		return
	}
	subkeys, _ := key.ReadSubKeyNames(-1)
	for _, name := range subkeys {
		child, err := registry.OpenKey(key, name, uint32(registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS))
		if err != nil {
			continue
		}
		collectRegistryStrings(child, depth+1, result)
		_ = child.Close()
	}
}

func registryTencentCandidates() []string {
	var result []string
	for _, keyPath := range []string{`Software\Tencent\Weixin`, `Software\Tencent\WeChat`} {
		result = append(result, registryCandidates(keyPath)...)
	}
	return uniquePaths(result)
}

func registryAppPathCandidates() []string {
	var result []string
	for _, executable := range []string{"Weixin.exe", "WeChat.exe"} {
		for _, keyPath := range []string{
			`Software\Microsoft\Windows\CurrentVersion\App Paths\` + executable,
		} {
			for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
				for _, access := range registryViews() {
					key, err := registry.OpenKey(root, keyPath, access)
					if err != nil {
						continue
					}
					result = append(result, registryStringValue(key, ""), registryStringValue(key, "Path"))
					_ = key.Close()
				}
			}
		}
	}
	return uniquePaths(result)
}

func registryUninstallCandidates() []string {
	var result []string
	const uninstallPath = `Software\Microsoft\Windows\CurrentVersion\Uninstall`
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, access := range registryViews() {
			key, err := registry.OpenKey(root, uninstallPath, access)
			if err != nil {
				continue
			}
			names, _ := key.ReadSubKeyNames(-1)
			for _, name := range names {
				child, err := registry.OpenKey(key, name, access)
				if err != nil {
					continue
				}
				displayName := strings.ToLower(registryStringValue(child, "DisplayName"))
				if strings.Contains(displayName, "weixin") ||
					strings.Contains(displayName, "wechat") ||
					strings.Contains(displayName, "微信") {
					result = append(
						result,
						registryStringValue(child, "InstallLocation"),
						registryDisplayIconPath(registryStringValue(child, "DisplayIcon")),
					)
				}
				_ = child.Close()
			}
			_ = key.Close()
		}
	}
	return uniquePaths(result)
}

func registryDisplayIconPath(value string) string {
	value = cleanInputPath(value)
	if comma := strings.LastIndex(value, ","); comma > 0 {
		suffix := strings.TrimSpace(value[comma+1:])
		suffix = strings.TrimPrefix(suffix, "-")
		if suffix != "" && strings.IndexFunc(suffix, func(value rune) bool {
			return value < '0' || value > '9'
		}) < 0 {
			value = strings.TrimSpace(value[:comma])
		}
	}
	return cleanInputPath(value)
}

func registryProtocolCandidates() []string {
	var result []string
	for _, protocol := range []string{"weixin", "wechat"} {
		keyPath := `Software\Classes\` + protocol + `\shell\open\command`
		for _, root := range []registry.Key{registry.CURRENT_USER, registry.CLASSES_ROOT} {
			for _, access := range registryViews() {
				key, err := registry.OpenKey(root, keyPath, access)
				if err != nil {
					continue
				}
				if value := registryStringValue(key, ""); value != "" {
					result = append(result, commandExecutable(value))
				}
				_ = key.Close()
			}
		}
	}
	return uniquePaths(result)
}

func commandExecutable(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if command[0] == '"' {
		if end := strings.Index(command[1:], `"`); end >= 0 {
			return cleanInputPath(command[:end+2])
		}
	}
	lower := strings.ToLower(command)
	if index := strings.Index(lower, ".exe"); index >= 0 {
		return cleanInputPath(command[:index+4])
	}
	if _, err := os.Stat(command); err == nil {
		return cleanInputPath(command)
	}
	return ""
}

func wechatProcessPaths() []string {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	var result []string
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if !strings.EqualFold(name, "Weixin.exe") && !strings.EqualFold(name, "WeChat.exe") {
			continue
		}
		process, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if openErr != nil {
			continue
		}
		buffer := make([]uint16, 1024)
		size := uint32(len(buffer))
		queryErr := windows.QueryFullProcessImageName(process, 0, &buffer[0], &size)
		_ = windows.CloseHandle(process)
		if queryErr == nil {
			result = append(result, windows.UTF16ToString(buffer[:size]))
		}
	}
	return uniquePaths(result)
}

func startMenuWeChatShortcuts(environment wechatEnvironment) []string {
	roots := []string{
		joinIfBase(environment.AppData, "Microsoft", "Windows", "Start Menu", "Programs"),
		joinIfBase(environment.ProgramData, "Microsoft", "Windows", "Start Menu", "Programs"),
		joinIfBase(environment.AppData, "Microsoft", "Internet Explorer", "Quick Launch", "User Pinned", "TaskBar"),
	}
	var result []string
	for _, root := range uniquePaths(roots) {
		for _, path := range findWeChatShortcuts(root, 5) {
			result = append(result, path)
		}
	}
	return uniquePaths(result)
}

func findWeChatShortcuts(root string, maxDepth int) []string {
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
			if !strings.EqualFold(filepath.Ext(entry.Name()), ".lnk") {
				continue
			}
			lower := strings.ToLower(entry.Name())
			if strings.Contains(lower, "weixin") ||
				strings.Contains(lower, "wechat") ||
				strings.Contains(entry.Name(), "微信") {
				result = append(result, path)
			}
		}
	}
	walk(root, 0)
	return result
}

func resolveWindowsShortcut(path string) (string, error) {
	script := `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$shell = New-Object -ComObject WScript.Shell
$shortcut = $shell.CreateShortcut($env:CASEBOOK_SHORTCUT)
[Console]::Out.Write([Environment]::ExpandEnvironmentVariables($shortcut.TargetPath))
`
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(
		ctx,
		"powershell.exe",
		"-NoLogo", "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass",
		"-EncodedCommand", encodePowerShell(script),
	)
	command.Env = append(os.Environ(), "CASEBOOK_SHORTCUT="+path)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", errors.New("读取快捷方式超时")
		}
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = "PowerShell 无法读取快捷方式"
		}
		return "", errors.New(detail)
	}
	target := cleanInputPath(stdout.String())
	if target == "" {
		return "", errors.New("快捷方式没有目标程序")
	}
	return target, nil
}

func inspectWeChatBridge(path string) (bool, string) {
	thisProcess, _ := os.Executable()
	executableDir := filepath.Dir(thisProcess)
	resolved := path
	if !filepath.IsAbs(resolved) && resolved != "" {
		resolved = filepath.Join(executableDir, resolved)
	}
	if strings.TrimSpace(resolved) == "" {
		return false, "未找到 wcocr.dll"
	}
	if regularFile(resolved) {
		return true, "wcocr.dll 已随应用提供"
	}
	return false, "未找到随应用提供的 wcocr.dll"
}

func wechatEngine(install wechatInstall) EngineInfo {
	return EngineInfo{
		ID:        EngineWeChatOCR,
		Name:      "微信 OCR",
		Version:   install.displayVersion(),
		Signature: wechatSignature(install),
		Available: true,
		Detail:    "已检测到 " + install.displayVersion(),
	}
}

func recognizeWeChat(path string, install wechatInstall, bridgePath string) (Result, error) {
	executable, err := os.Executable()
	if err != nil {
		return Result{}, errors.New("无法定位微信 OCR 辅助进程")
	}
	request := wechatHelperRequest{
		BridgePath: bridgePath,
		OCRPath:    install.OCRPath,
		RuntimeDir: install.RuntimeDir,
		ImagePath:  path,
		Engine:     wechatEngine(install),
	}
	input, err := json.Marshal(request)
	if err != nil {
		return Result{}, errors.New("无法准备微信 OCR 任务")
	}

	ctx, cancel := context.WithTimeout(context.Background(), wechatRecognitionTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, executable, WeChatCommandName)
	command.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	command.Cancel = func() error {
		return terminateProcessTree(command.Process)
	}
	command.WaitDelay = 5 * time.Second

	runErr := command.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Result{}, errors.New("微信 OCR 超过 45 秒未返回结果")
	}
	if runErr != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return Result{}, fmt.Errorf("微信 OCR 辅助进程异常退出：%s", detail)
		}
		return Result{}, errors.New("微信 OCR 辅助进程异常退出")
	}
	return parseHelperResponse(stdout.Bytes())
}

func parseHelperResponse(data []byte) (Result, error) {
	var response wechatHelperResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return Result{}, errors.New("微信 OCR 返回了无效结果")
	}
	if !response.OK {
		if response.Error == "" {
			response.Error = "微信 OCR 未能处理该图片"
		}
		return Result{}, errors.New(response.Error)
	}
	return response.Result, nil
}

func terminateProcessTree(process *os.Process) error {
	if process == nil {
		return nil
	}
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	killer := exec.Command(
		filepath.Join(systemRoot, "System32", "taskkill.exe"),
		"/PID", strconv.Itoa(process.Pid),
		"/T", "/F",
	)
	killer.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := killer.Run(); err == nil {
		return nil
	}
	return process.Kill()
}

func RunWeChatCommand() int {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		writeWeChatCommandResponse(wechatHelperResponse{Error: "无法读取微信 OCR 任务"})
		return 0
	}
	var request wechatHelperRequest
	if json.Unmarshal(data, &request) != nil {
		writeWeChatCommandResponse(wechatHelperResponse{Error: "微信 OCR 任务格式无效"})
		return 0
	}
	result, err := recognizeWeChatInProcess(request)
	if err != nil {
		writeWeChatCommandResponse(wechatHelperResponse{Error: err.Error()})
		return 0
	}
	writeWeChatCommandResponse(wechatHelperResponse{OK: true, Result: result})
	return 0
}

func writeWeChatCommandResponse(response wechatHelperResponse) {
	encoded, err := json.Marshal(response)
	if err != nil {
		return
	}
	_, _ = os.Stdout.Write(encoded)
}

func recognizeWeChatInProcess(request wechatHelperRequest) (Result, error) {
	executable, err := os.Executable()
	if err != nil {
		return Result{}, errors.New("无法定位微信 OCR 辅助进程")
	}
	expectedBridge := filepath.Join(filepath.Dir(executable), "wcocr.dll")
	if !strings.EqualFold(filepath.Clean(request.BridgePath), filepath.Clean(expectedBridge)) {
		return Result{}, errors.New("微信 OCR 只允许加载随应用提供的 wcocr.dll")
	}
	request.BridgePath = expectedBridge
	for _, requirement := range []struct {
		label string
		path  string
		isDir bool
	}{
		{label: "wcocr.dll", path: request.BridgePath},
		{label: "微信 OCR 插件", path: request.OCRPath},
		{label: "微信运行目录", path: request.RuntimeDir, isDir: true},
		{label: "图片", path: request.ImagePath},
	} {
		valid := regularFile(requirement.path)
		if requirement.isDir {
			info, err := os.Stat(requirement.path)
			valid = err == nil && info.IsDir()
		}
		if !valid {
			return Result{}, fmt.Errorf("微信 OCR 缺少%s", requirement.label)
		}
	}

	library := syscall.NewLazyDLL(request.BridgePath)
	if err := library.Load(); err != nil {
		return Result{}, fmt.Errorf("无法加载 wcocr.dll（请确认 Microsoft Visual C++ 运行库已安装）：%v", err)
	}
	recognizeProcedure := library.NewProc("wechat_ocr")
	if err := recognizeProcedure.Find(); err != nil {
		return Result{}, errors.New("wcocr.dll 缺少 wechat_ocr 接口")
	}
	stopProcedure := library.NewProc("stop_ocr")
	if err := stopProcedure.Find(); err != nil {
		return Result{}, errors.New("wcocr.dll 缺少 stop_ocr 接口")
	}

	ocrPath, err := syscall.UTF16PtrFromString(request.OCRPath)
	if err != nil {
		return Result{}, errors.New("微信 OCR 插件路径无效")
	}
	runtimeDir, err := syscall.UTF16PtrFromString(request.RuntimeDir)
	if err != nil {
		return Result{}, errors.New("微信运行目录无效")
	}
	imagePath, err := syscall.BytePtrFromString(request.ImagePath)
	if err != nil {
		return Result{}, errors.New("图片路径无效")
	}
	var payloadMu sync.Mutex
	var payload string
	var payloadSet bool
	callback := syscall.NewCallback(func(value uintptr) uintptr {
		text := readCStyleString(value)
		payloadMu.Lock()
		payload = text
		payloadSet = true
		payloadMu.Unlock()
		return 0
	})

	resultCode, _, callErr := recognizeProcedure.Call(
		uintptr(unsafe.Pointer(ocrPath)),
		uintptr(unsafe.Pointer(runtimeDir)),
		uintptr(unsafe.Pointer(imagePath)),
		callback,
	)
	runtime.KeepAlive(ocrPath)
	runtime.KeepAlive(runtimeDir)
	runtime.KeepAlive(imagePath)
	if resultCode == 0 {
		if callErr != nil {
			return Result{}, fmt.Errorf("微信 OCR 调用失败：%v", callErr)
		}
		return Result{}, errors.New("微信 OCR 初始化或识别失败")
	}
	_, _, _ = stopProcedure.Call()

	payloadMu.Lock()
	value := payload
	ok := payloadSet
	payloadMu.Unlock()
	if !ok {
		return Result{}, errors.New("微信 OCR 未返回识别结果")
	}
	text, err := parseWeChatJSON([]byte(value))
	if err != nil {
		return Result{}, err
	}
	return resultForText(text, request.Engine), nil
}

func readCStyleString(pointer uintptr) string {
	if pointer == 0 {
		return ""
	}
	var data []byte
	for offset := uintptr(0); ; offset++ {
		value := *(*byte)(unsafe.Pointer(pointer + offset))
		if value == 0 {
			break
		}
		data = append(data, value)
	}
	return string(data)
}
