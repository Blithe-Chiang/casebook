package ocr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverWeChatPrefersNewestWeixinInstall(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "appdata")
	programFiles := filepath.Join(root, "program-files")

	writeWeChatFixture(t, appData,
		"Tencent", "xwechat", "XPlugin", "plugins", "WeChatOcr", "8011", "extracted", "wxocr.dll")
	writeWeChatFixture(t, appData,
		"Tencent", "xwechat", "XPlugin", "plugins", "WeChatOcr", "8012", "extracted", "wxocr.dll")
	writeWeChatFixture(t, appData,
		"Tencent", "WeChat", "XPlugin", "Plugins", "WeChatOCR", "7079", "extracted", "WeChatOCR.exe")
	writeWeChatFixture(t, programFiles,
		"Tencent", "Weixin", "4.0.2.13", "mmmojo_64.dll")
	writeWeChatFixture(t, programFiles,
		"Tencent", "Weixin", "4.0.3.7", "mmmojo_64.dll")
	writeWeChatFixture(t, programFiles,
		"Tencent", "WeChat", "[3.9.11.25]", "mmmojo_64.dll")

	install, err := discoverWeChat(wechatEnvironment{
		AppData:      appData,
		ProgramFiles: programFiles,
	})
	if err != nil {
		t.Fatal(err)
	}
	if install.Family != wechatFamilyWeixin4 {
		t.Fatalf("family = %q, want Weixin 4.x", install.Family)
	}
	if install.PluginVersion != "8012" {
		t.Fatalf("plugin version = %q, want 8012", install.PluginVersion)
	}
	if install.RuntimeVersion != "4.0.3.7" {
		t.Fatalf("runtime version = %q, want 4.0.3.7", install.RuntimeVersion)
	}
	if filepath.Base(install.OCRPath) != "wxocr.dll" {
		t.Fatalf("OCR path = %q", install.OCRPath)
	}
	if filepath.Base(install.RuntimeDir) != "4.0.3.7" {
		t.Fatalf("runtime dir = %q", install.RuntimeDir)
	}
}

func TestDiscoverWeChatFallsBackToWeChat3(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "appdata")
	programFilesX86 := filepath.Join(root, "program-files-x86")

	writeWeChatFixture(t, appData,
		"Tencent", "WeChat", "XPlugin", "Plugins", "WeChatOCR", "7079", "extracted", "WeChatOCR.exe")
	writeWeChatFixture(t, programFilesX86,
		"Tencent", "WeChat", "[3.9.11.25]", "mmmojo_64.dll")

	install, err := discoverWeChat(wechatEnvironment{
		AppData:         appData,
		ProgramFilesX86: programFilesX86,
	})
	if err != nil {
		t.Fatal(err)
	}
	if install.Family != wechatFamilyWeChat3 {
		t.Fatalf("family = %q, want WeChat 3.x", install.Family)
	}
	if install.PluginVersion != "7079" || install.RuntimeVersion != "3.9.11.25" {
		t.Fatalf("versions = plugin %q runtime %q", install.PluginVersion, install.RuntimeVersion)
	}
}

func TestDiscoverWeChatRequiresPluginAndRuntime(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "appdata")
	writeWeChatFixture(t, appData,
		"Tencent", "WeChat", "XPlugin", "Plugins", "WeChatOCR", "7079", "extracted", "WeChatOCR.exe")
	if _, err := discoverWeChat(wechatEnvironment{AppData: appData}); err == nil {
		t.Fatal("discovery succeeded without a WeChat runtime")
	}
}

func TestDiscoverWeChatAtResolvesShortcutToCustomInstall(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "appdata")
	customInstall := filepath.Join(root, "custom-apps", "weixin")
	writeWeChatFixture(t, appData,
		"Tencent", "xwechat", "XPlugin", "plugins", "WeChatOcr", "8031", "extracted", "wxocr.dll")
	writeWeChatFixture(t, customInstall, "4.2.1.8", "mmmojo_64.dll")
	writeWeChatFixture(t, customInstall, "4.2.1.8", "Weixin.exe")
	shortcut := filepath.Join(root, "Weixin.lnk")
	if err := os.WriteFile(shortcut, []byte("shortcut"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved := filepath.Join(customInstall, "4.2.1.8", "Weixin.exe")
	install, err := discoverWeChatAt(wechatEnvironment{
		AppData: appData,
		ShortcutResolver: func(path string) (string, error) {
			if path != shortcut {
				t.Fatalf("resolver path = %q, want %q", path, shortcut)
			}
			return resolved, nil
		},
	}, shortcut)
	if err != nil {
		t.Fatal(err)
	}
	if install.Family != wechatFamilyWeixin4 {
		t.Fatalf("family = %q, want Weixin 4.x", install.Family)
	}
	if install.RuntimeDir != filepath.Dir(resolved) {
		t.Fatalf("runtime dir = %q, want %q", install.RuntimeDir, filepath.Dir(resolved))
	}
	if install.RuntimeVersion != "4.2.1.8" {
		t.Fatalf("runtime version = %q, want 4.2.1.8", install.RuntimeVersion)
	}
	if install.Source != "手动指定（快捷方式）" {
		t.Fatalf("source = %q", install.Source)
	}
}

func TestDiscoverWeChatAtFindsInstallDirectoryWithoutFamilyInPath(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "appdata")
	customInstall := filepath.Join(root, "custom-apps", "messenger")
	writeWeChatFixture(t, appData,
		"Tencent", "xwechat", "XPlugin", "plugins", "WeChatOcr", "8032", "extracted", "wxocr.dll")
	writeWeChatFixture(t, customInstall, "4.2.2.1", "mmmojo_64.dll")
	writeWeChatFixture(t, customInstall, "4.2.2.1", "Weixin.exe")

	install, err := discoverWeChatAt(wechatEnvironment{AppData: appData}, customInstall)
	if err != nil {
		t.Fatal(err)
	}
	if install.Family != wechatFamilyWeixin4 || install.RuntimeVersion != "4.2.2.1" {
		t.Fatalf("install = %+v", install)
	}
}

func TestDiscoverWeChatAtRejectsUnrelatedExecutable(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "notepad.exe")
	if err := os.WriteFile(executable, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := discoverWeChatAt(wechatEnvironment{}, executable); err == nil {
		t.Fatal("unrelated executable was accepted as a WeChat location")
	}
}

func TestDiscoverCustomWeChatBundleWithBundledRuntime(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "STranslate", "wco_data")
	writeWeChatFixture(t, bundle, "WeChatOCR.exe")
	writeWeChatFixture(t, bundle, "mmmojo_64.dll")
	writeWeChatFixture(t, bundle, "mmmojo.dll")
	writeWeChatFixture(t, bundle, "x64.config")
	writeWeChatFixture(t, bundle, "Model", "OCRDetFP32.xnet.nas")

	install, err := discoverWeChatAt(wechatEnvironment{}, bundle)
	if err != nil {
		t.Fatal(err)
	}
	if !install.Custom {
		t.Fatalf("install was not marked custom: %+v", install)
	}
	if install.Family != wechatFamilyWeChat3 {
		t.Fatalf("family = %q, want WeChat 3.x", install.Family)
	}
	if install.OCRPath != filepath.Join(bundle, "WeChatOCR.exe") {
		t.Fatalf("OCR path = %q", install.OCRPath)
	}
	if install.ModelDir != filepath.Join(bundle, "Model") {
		t.Fatalf("model dir = %q", install.ModelDir)
	}
	if install.RuntimeDir != bundle {
		t.Fatalf("runtime dir = %q, want %q", install.RuntimeDir, bundle)
	}
	if install.Source != "自定义 OCR 运行包" {
		t.Fatalf("source = %q", install.Source)
	}
	if got := install.displayVersion(); got != "自定义微信 OCR · wco_data" {
		t.Fatalf("display version = %q", got)
	}
}

func TestDiscoverCustomWeChatBundleWithNestedExecutable(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "portable-wechat-ocr")
	writeWeChatFixture(t, bundle, "mmmojo_64.dll")
	writeWeChatFixture(t, bundle, "WeChatOCR", "WeChatOCR.exe")
	writeWeChatFixture(t, bundle, "WeChatOCR", "Model", "RecDict")

	install, err := discoverWeChatAt(wechatEnvironment{}, bundle)
	if err != nil {
		t.Fatal(err)
	}
	if install.OCRPath != filepath.Join(bundle, "WeChatOCR", "WeChatOCR.exe") {
		t.Fatalf("OCR path = %q", install.OCRPath)
	}
	if install.ModelDir != filepath.Join(bundle, "WeChatOCR", "Model") {
		t.Fatalf("model dir = %q", install.ModelDir)
	}
	if install.RuntimeDir != bundle {
		t.Fatalf("runtime dir = %q, want %q", install.RuntimeDir, bundle)
	}
}

func TestDiscoverCustomWeChatBundleFallsBackToInstalledRuntime(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "custom-ocr")
	writeWeChatFixture(t, bundle, "WeChatOCR.exe")
	writeWeChatFixture(t, bundle, "Model", "RecDict")
	programFilesX86 := filepath.Join(root, "program-files-x86")
	runtimeDir := filepath.Join(programFilesX86, "Tencent", "WeChat", "[3.9.11.25]")
	writeWeChatFixture(t, runtimeDir, "mmmojo_64.dll")

	install, err := discoverWeChatAt(wechatEnvironment{
		ProgramFilesX86: programFilesX86,
	}, bundle)
	if err != nil {
		t.Fatal(err)
	}
	if !install.Custom {
		t.Fatalf("install was not marked custom: %+v", install)
	}
	if install.RuntimeDir != runtimeDir {
		t.Fatalf("runtime dir = %q, want %q", install.RuntimeDir, runtimeDir)
	}
	if install.RuntimeVersion != "3.9.11.25" {
		t.Fatalf("runtime version = %q", install.RuntimeVersion)
	}
	if !strings.Contains(install.Source, "复用本机微信运行组件") {
		t.Fatalf("source = %q", install.Source)
	}
}

func TestDiscoverCustomWeChatBundleReportsMissingParts(t *testing.T) {
	root := t.TempDir()
	missingModel := filepath.Join(root, "missing-model")
	writeWeChatFixture(t, missingModel, "WeChatOCR.exe")
	writeWeChatFixture(t, missingModel, "mmmojo_64.dll")
	if _, err := discoverWeChatAt(wechatEnvironment{}, missingModel); err == nil ||
		!strings.Contains(err.Error(), "缺少 Model") {
		t.Fatalf("missing model error = %v", err)
	}

	emptyModel := filepath.Join(root, "empty-model")
	writeWeChatFixture(t, emptyModel, "WeChatOCR.exe")
	writeWeChatFixture(t, emptyModel, "mmmojo_64.dll")
	if err := os.MkdirAll(filepath.Join(emptyModel, "Model"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := discoverWeChatAt(wechatEnvironment{}, emptyModel); err == nil ||
		!strings.Contains(err.Error(), "Model 模型目录为空") {
		t.Fatalf("empty model error = %v", err)
	}

	missingRuntime := filepath.Join(root, "missing-runtime")
	writeWeChatFixture(t, missingRuntime, "WeChatOCR.exe")
	writeWeChatFixture(t, missingRuntime, "Model", "RecDict")
	if _, err := discoverWeChatAt(wechatEnvironment{}, missingRuntime); err == nil ||
		!strings.Contains(err.Error(), "mmmojo_64.dll") {
		t.Fatalf("missing runtime error = %v", err)
	}
}

func TestDiscoverCustomWeChatBundleResolvesShortcut(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "wco_data")
	writeWeChatFixture(t, bundle, "WeChatOCR.exe")
	writeWeChatFixture(t, bundle, "mmmojo_64.dll")
	writeWeChatFixture(t, bundle, "Model", "RecDict")
	shortcut := filepath.Join(root, "WeChatOCR.lnk")
	if err := os.WriteFile(shortcut, []byte("shortcut"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved := filepath.Join(bundle, "WeChatOCR.exe")
	install, err := discoverWeChatAt(wechatEnvironment{
		ShortcutResolver: func(path string) (string, error) {
			if path != shortcut {
				t.Fatalf("resolver path = %q, want %q", path, shortcut)
			}
			return resolved, nil
		},
	}, shortcut)
	if err != nil {
		t.Fatal(err)
	}
	if !install.Custom || install.OCRPath != resolved {
		t.Fatalf("install = %+v", install)
	}
	if install.Source != "自定义 OCR 运行包（快捷方式）" {
		t.Fatalf("source = %q", install.Source)
	}
}

func TestCustomWeChatBundleSignatureChangesWithModel(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "wco_data")
	writeWeChatFixture(t, bundle, "WeChatOCR.exe")
	writeWeChatFixture(t, bundle, "mmmojo_64.dll")
	writeWeChatFixture(t, bundle, "Model", "first.xnet")

	first, err := discoverWeChatAt(wechatEnvironment{}, bundle)
	if err != nil {
		t.Fatal(err)
	}
	firstSignature := wechatSignature(first)
	writeWeChatFixture(t, bundle, "Model", "second.xnet")
	second, err := discoverWeChatAt(wechatEnvironment{}, bundle)
	if err != nil {
		t.Fatal(err)
	}
	if secondSignature := wechatSignature(second); secondSignature == firstSignature {
		t.Fatalf("custom signature did not change after model update: %q", secondSignature)
	}
}

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		left, right string
		want        int
	}{
		{"8012", "8011", 1},
		{"4.0.3.7", "4.0.2.13", 1},
		{"[3.9.11.25]", "3.9.9.20", 1},
		{"4.0", "4.0.0", 0},
	}
	for _, test := range cases {
		if got := compareVersion(test.left, test.right); got != test.want {
			t.Fatalf("compareVersion(%q, %q) = %d, want %d", test.left, test.right, got, test.want)
		}
	}
}

func writeWeChatFixture(t *testing.T, root string, parts ...string) {
	t.Helper()
	path := filepath.Join(append([]string{root}, parts...)...)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
}
