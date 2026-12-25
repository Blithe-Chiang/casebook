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

	"golang.org/x/sys/windows/registry"
)

const wechatRecognitionTimeout = 45 * time.Second

func currentWeChatEnvironment() wechatEnvironment {
	environment := wechatEnvironment{
		AppData:         os.Getenv("APPDATA"),
		ProgramFiles:    os.Getenv("ProgramFiles"),
		ProgramFilesX86: os.Getenv("ProgramFiles(x86)"),
		LocalAppData:    os.Getenv("LOCALAPPDATA"),
	}
	for _, entry := range []struct {
		keyPath string
		family  string
	}{
		{keyPath: `Software\Tencent\Weixin`, family: wechatFamilyWeixin4},
		{keyPath: `Software\Tencent\WeChat`, family: wechatFamilyWeChat3},
	} {
		for _, path := range registryInstallPaths(entry.keyPath) {
			environment.ExtraRuntimeRoots = append(environment.ExtraRuntimeRoots, wechatRuntimeRoot{
				family: entry.family,
				path:   path,
			})
		}
	}
	return environment
}

func registryInstallPaths(keyPath string) []string {
	var result []string
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		key, err := registry.OpenKey(root, keyPath, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := key.ReadValueNames(-1)
		for _, name := range names {
			value, _, err := key.GetStringValue(name)
			if err != nil || strings.TrimSpace(value) == "" {
				continue
			}
			clean := filepath.Clean(value)
			if info, err := os.Stat(clean); err == nil && info.IsDir() {
				result = append(result, clean)
			}
		}
		_ = key.Close()
	}
	return uniquePaths(result)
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
