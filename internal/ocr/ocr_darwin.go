//go:build darwin

package ocr

import (
	"errors"
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	frameworkOnce sync.Once
	frameworkErr  error
	poolPush      uintptr
	poolPop       uintptr
	selectors     = map[string]objc.SEL{}
	selectorMu    sync.Mutex
)

func systemEngine() EngineInfo {
	return EngineInfo{
		ID:        EngineAppleVision,
		Name:      "macOS 系统文字识别",
		Version:   "Vision",
		Signature: engineSignature(EngineAppleVision, "vision-system"),
		Available: true,
		Detail:    "使用系统 Vision framework，离线识别中文和英文。",
	}
}

func detectEngines(options Options) ([]EngineInfo, bool, string, WeChatStatus) {
	return []EngineInfo{systemEngine()}, false, "微信 OCR 仅在 Windows x64 上可用", WeChatStatus{
		ConfiguredPath: options.WeChatPath,
		Manual:         options.WeChatPath != "",
		Detail:         "微信 OCR 仅在 Windows x64 上可用",
	}
}

func recognizeWithOptions(path string, _ Options) (Result, error) {
	text, err := recognize(path)
	if err != nil {
		return Result{}, err
	}
	return resultForText(text, systemEngine()), nil
}

func RunWeChatCommand() int {
	return 2
}

func selector(name string) objc.SEL {
	selectorMu.Lock()
	defer selectorMu.Unlock()
	if value, ok := selectors[name]; ok {
		return value
	}
	value := objc.RegisterName(name)
	selectors[name] = value
	return value
}

func loadFrameworks() error {
	frameworkOnce.Do(func() {
		paths := []string{
			"/usr/lib/libobjc.A.dylib",
			"/System/Library/Frameworks/Foundation.framework/Foundation",
			"/System/Library/Frameworks/Vision.framework/Vision",
		}
		for _, path := range paths {
			if _, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
				frameworkErr = err
				return
			}
		}
		var err error
		poolPush, err = purego.Dlsym(purego.RTLD_DEFAULT, "objc_autoreleasePoolPush")
		if err != nil {
			frameworkErr = err
			return
		}
		poolPop, err = purego.Dlsym(purego.RTLD_DEFAULT, "objc_autoreleasePoolPop")
		if err != nil {
			frameworkErr = err
		}
	})
	return frameworkErr
}

func recognize(path string) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("system OCR is only available on macOS")
	}
	if err := loadFrameworks(); err != nil {
		return "", err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(poolPush)
	defer purego.SyscallN(poolPop, pool)

	requestClass := objc.GetClass("VNRecognizeTextRequest")
	handlerClass := objc.GetClass("VNImageRequestHandler")
	urlClass := objc.GetClass("NSURL")
	arrayClass := objc.GetClass("NSMutableArray")
	stringClass := objc.GetClass("NSString")
	dictionaryClass := objc.GetClass("NSDictionary")
	if requestClass == 0 || handlerClass == 0 || urlClass == 0 || arrayClass == 0 || stringClass == 0 || dictionaryClass == 0 {
		return "", errors.New("system Vision framework is unavailable")
	}

	pathObject := objc.ID(stringClass).Send(selector("stringWithUTF8String:"), path+"\x00")
	url := objc.ID(urlClass).Send(selector("fileURLWithPath:"), pathObject)
	if url == 0 {
		return "", errors.New("cannot open image")
	}
	request := objc.ID(requestClass).Send(selector("alloc")).Send(selector("init"))
	if request == 0 {
		return "", errors.New("cannot create OCR request")
	}
	request.Send(selector("setRecognitionLevel:"), int64(0))
	request.Send(selector("setUsesLanguageCorrection:"), true)

	languages := objc.ID(arrayClass).Send(selector("array"))
	for _, language := range []string{"zh-Hans", "en-US"} {
		value := objc.ID(stringClass).Send(selector("stringWithUTF8String:"), language+"\x00")
		languages.Send(selector("addObject:"), value)
	}
	request.Send(selector("setRecognitionLanguages:"), languages)

	options := objc.ID(dictionaryClass).Send(selector("dictionary"))
	handler := objc.ID(handlerClass).Send(selector("alloc")).Send(selector("initWithURL:options:"), url, options)
	if handler == 0 {
		return "", errors.New("cannot create OCR handler")
	}
	requests := objc.ID(arrayClass).Send(selector("array"))
	requests.Send(selector("addObject:"), request)
	handler.Send(selector("performRequests:error:"), requests, uintptr(0))

	results := objc.Send[objc.ID](request, selector("results"))
	if results == 0 {
		return "", nil
	}
	count := objc.Send[uint64](results, selector("count"))
	lines := make([]string, 0, count)
	for index := uint64(0); index < count; index++ {
		observation := objc.Send[objc.ID](results, selector("objectAtIndex:"), index)
		candidates := objc.Send[objc.ID](observation, selector("topCandidates:"), uint64(1))
		candidate := objc.Send[objc.ID](candidates, selector("firstObject"))
		if candidate == 0 {
			continue
		}
		textObject := objc.Send[objc.ID](candidate, selector("string"))
		if textObject == 0 {
			continue
		}
		text := strings.TrimSpace(objc.Send[string](textObject, selector("UTF8String")))
		if text != "" {
			lines = append(lines, text)
		}
	}
	return strings.Join(lines, "\n"), nil
}
