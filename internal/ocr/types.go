package ocr

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

const (
	ModeSystem = "system"
	ModeAuto   = "auto"
)

const (
	EngineWindowsOCR  = "windows-ocr"
	EngineAppleVision = "apple-vision"
	EngineWeChatOCR   = "wechat-ocr"
	EngineUnsupported = "unsupported-ocr"
)

const (
	pipelineVersion     = "1"
	wechatBridgeVersion = "1"
	WeChatCommandName   = "__casebook-ocr-wechat"
)

type Options struct {
	Mode       string `json:"mode,omitempty"`
	BridgePath string `json:"bridge_path,omitempty"`
	WeChatPath string `json:"wechat_path,omitempty"`
}

type Result struct {
	Text           string `json:"text,omitempty"`
	Engine         string `json:"engine,omitempty"`
	EngineVersion  string `json:"engine_version,omitempty"`
	Signature      string `json:"signature,omitempty"`
	FallbackFrom   string `json:"fallback_from,omitempty"`
	FallbackReason string `json:"fallback_reason,omitempty"`
}

type EngineInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	Signature string `json:"signature,omitempty"`
	Available bool   `json:"available"`
	Detail    string `json:"detail,omitempty"`
}

type Detection struct {
	Mode            string       `json:"mode"`
	Preferred       EngineInfo   `json:"preferred"`
	Engines         []EngineInfo `json:"engines"`
	BridgeAvailable bool         `json:"bridge_available"`
	BridgeDetail    string       `json:"bridge_detail,omitempty"`
	BridgePath      string       `json:"bridge_path,omitempty"`
	WeChat          WeChatStatus `json:"wechat"`
}

type WeChatStatus struct {
	Supported      bool   `json:"supported"`
	Available      bool   `json:"available"`
	Manual         bool   `json:"manual,omitempty"`
	Custom         bool   `json:"custom,omitempty"`
	ConfiguredPath string `json:"configured_path,omitempty"`
	Version        string `json:"version,omitempty"`
	OCRPath        string `json:"ocr_path,omitempty"`
	ModelDir       string `json:"model_dir,omitempty"`
	RuntimeDir     string `json:"runtime_dir,omitempty"`
	Source         string `json:"source,omitempty"`
	Detail         string `json:"detail,omitempty"`
}

func NormalizeMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ModeSystem:
		return ModeSystem, nil
	case ModeAuto:
		return ModeAuto, nil
	default:
		return "", errors.New("不支持的 OCR 引擎模式")
	}
}

func engineSignature(engine, version string, extra ...string) string {
	parts := []string{engine, version, "ocr-" + pipelineVersion}
	parts = append(parts, extra...)
	digest := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return engine + ":" + hex.EncodeToString(digest[:8])
}

func wechatSignature(install wechatInstall) string {
	if install.Custom {
		return engineSignature(
			EngineWeChatOCR,
			"wcocr-"+wechatBridgeVersion,
			"custom="+install.customFingerprint(),
		)
	}
	return engineSignature(
		EngineWeChatOCR,
		"wcocr-"+wechatBridgeVersion,
		"family="+install.Family,
		"runtime="+install.RuntimeVersion,
		"plugin="+install.PluginVersion,
	)
}

func resultForText(text string, engine EngineInfo) Result {
	return Result{
		Text:          text,
		Engine:        engine.ID,
		EngineVersion: engine.Version,
		Signature:     engine.Signature,
	}
}
