//go:build windows

package ocr

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf16"
)

const windowsScript = `
$ErrorActionPreference = 'Stop'
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType = WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType = WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Foundation, ContentType = WindowsRuntime]
$null = [Windows.Globalization.Language, Windows.Foundation, ContentType = WindowsRuntime]
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1'
})[0]
function Await($operation, $resultType) {
    $method = $asTaskGeneric.MakeGenericMethod($resultType)
    $task = $method.Invoke($null, @($operation))
    $task.Wait(-1) | Out-Null
    return $task.Result
}
$path = [Environment]::GetEnvironmentVariable('CASEBOOK_OCR_INPUT')
$file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync($path)) ([Windows.Storage.StorageFile])
$stream = Await ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
$decoder = Await ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
$bitmap = Await ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
$engine = $null
foreach ($tag in @('zh-Hans-CN', 'en-US')) {
    try {
        $language = [Windows.Globalization.Language]::new($tag)
        $candidate = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($language)
        if ($null -ne $candidate) { $engine = $candidate; break }
    } catch {}
}
if ($null -eq $engine) {
    $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
}
if ($null -eq $engine) { throw 'No OCR language is installed' }
$result = Await ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
$lines = foreach ($line in $result.Lines) {
    (($line.Words | ForEach-Object { $_.Text }) -join ' ').Trim()
}
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
[Console]::Out.Write(($lines -join [Environment]::NewLine))
`

func systemEngine() EngineInfo {
	return EngineInfo{
		ID:        EngineWindowsOCR,
		Name:      "Windows 自带 OCR",
		Version:   "Windows.Media.Ocr",
		Signature: engineSignature(EngineWindowsOCR, "windows-system"),
		Available: true,
		Detail:    "使用 Windows 已安装的 OCR 语言包，优先识别简体中文和英文。",
	}
}

func detectEngines(options Options) ([]EngineInfo, bool, string, WeChatStatus) {
	system := systemEngine()
	wechat := EngineInfo{
		ID:     EngineWeChatOCR,
		Name:   "微信 OCR",
		Detail: "需要本机已安装微信 3.x 或 Weixin 4.x",
	}
	bridgeAvailable, bridgeDetail := inspectWeChatBridge(options.BridgePath)
	wechat.Detail = bridgeDetail + "；" + wechat.Detail
	status := WeChatStatus{
		Supported:      true,
		Manual:         strings.TrimSpace(options.WeChatPath) != "",
		ConfiguredPath: strings.TrimSpace(options.WeChatPath),
		Detail:         bridgeDetail,
	}
	if bridgeAvailable {
		environment := currentWeChatEnvironment()
		var install wechatInstall
		var err error
		if status.Manual {
			install, err = discoverWeChatAt(environment, options.WeChatPath)
		} else {
			install, err = discoverWeChat(environment)
		}
		if err != nil {
			if status.Manual {
				status.Detail = "指定位置不可用：" + err.Error()
			} else {
				status.Detail = err.Error() + "；可拖入微信快捷方式或手动选择位置"
			}
			wechat.Detail = bridgeDetail + "；" + status.Detail
		} else {
			wechat = wechatEngine(install)
			status.Available = true
			status.Version = install.displayVersion()
			status.Custom = install.Custom
			status.OCRPath = install.OCRPath
			status.ModelDir = install.ModelDir
			status.RuntimeDir = install.RuntimeDir
			status.Source = install.Source
			status.Detail = "已检测到 " + install.displayVersion()
		}
	}
	return []EngineInfo{system, wechat}, bridgeAvailable, bridgeDetail, status
}

func recognizeWithOptions(path string, options Options) (Result, error) {
	system := systemEngine()
	if options.Mode == ModeSystem {
		text, err := recognizeSystem(path)
		if err != nil {
			return Result{}, err
		}
		return resultForText(text, system), nil
	}

	var fallbackReason string
	bridgeAvailable, bridgeDetail := inspectWeChatBridge(options.BridgePath)
	if !bridgeAvailable {
		fallbackReason = bridgeDetail
	} else {
		environment := currentWeChatEnvironment()
		var install wechatInstall
		var err error
		if strings.TrimSpace(options.WeChatPath) != "" {
			install, err = discoverWeChatAt(environment, options.WeChatPath)
		} else {
			install, err = discoverWeChat(environment)
		}
		if err != nil {
			fallbackReason = err.Error()
		} else {
			result, recognizeErr := recognizeWeChat(path, install, options.BridgePath)
			if recognizeErr == nil {
				return result, nil
			}
			fallbackReason = recognizeErr.Error()
		}
	}

	text, systemErr := recognizeSystem(path)
	if systemErr != nil {
		if fallbackReason != "" {
			return Result{}, fmt.Errorf("微信 OCR 不可用（%s），Windows 自带 OCR 也未能处理该图片", fallbackReason)
		}
		return Result{}, systemErr
	}
	result := resultForText(text, system)
	result.FallbackFrom = EngineWeChatOCR
	result.FallbackReason = fallbackReason
	return result, nil
}

func recognizeSystem(path string) (string, error) {
	encoded := encodePowerShell(windowsScript)
	command := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encoded)
	command.Env = append(os.Environ(), "CASEBOOK_OCR_INPUT="+path)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return "", errors.New("Windows OCR failed")
	}
	return strings.TrimSpace(stdout.String()), nil
}

func encodePowerShell(value string) string {
	codeUnits := utf16.Encode([]rune(value))
	data := make([]byte, len(codeUnits)*2)
	for index, value := range codeUnits {
		data[index*2] = byte(value)
		data[index*2+1] = byte(value >> 8)
	}
	return base64.StdEncoding.EncodeToString(data)
}
