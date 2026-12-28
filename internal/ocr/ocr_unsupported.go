//go:build !darwin && !windows

package ocr

import "errors"

func systemEngine() EngineInfo {
	return EngineInfo{
		ID:        EngineUnsupported,
		Name:      "系统 OCR 不可用",
		Version:   "unsupported",
		Signature: engineSignature(EngineUnsupported, "unsupported"),
		Available: false,
		Detail:    "当前平台没有可用的系统 OCR",
	}
}

func detectEngines(options Options) ([]EngineInfo, bool, string, WeChatStatus) {
	return []EngineInfo{systemEngine()}, false, "微信 OCR 仅在 Windows x64 上可用", WeChatStatus{
		ConfiguredPath: options.WeChatPath,
		Manual:         options.WeChatPath != "",
		Detail:         "微信 OCR 仅在 Windows x64 上可用",
	}
}

func recognizeWithOptions(string, Options) (Result, error) {
	return Result{}, errors.New("当前平台没有可用的系统 OCR")
}

func RunWeChatCommand() int {
	return 2
}
