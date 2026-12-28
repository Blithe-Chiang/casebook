package ocr

import (
	"os"
	"path/filepath"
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
