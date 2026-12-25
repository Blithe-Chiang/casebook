package ocr

func Recognize(path string) (string, error) {
	result, err := RecognizeWithOptions(path, Options{})
	if err != nil {
		return "", err
	}
	return result.Text, nil
}

func RecognizeWithOptions(path string, options Options) (Result, error) {
	mode, err := NormalizeMode(options.Mode)
	if err != nil {
		return Result{}, err
	}
	options.Mode = mode
	return recognizeWithOptions(path, options)
}

func Detect(options Options) Detection {
	mode, err := NormalizeMode(options.Mode)
	if err != nil {
		mode = ModeSystem
	}
	options.Mode = mode
	engines, bridgeAvailable, bridgeDetail := detectEngines(options)
	preferred := engines[0]
	if mode != ModeSystem {
		for _, engine := range engines {
			if engine.ID == EngineWeChatOCR && engine.Available {
				preferred = engine
				break
			}
		}
	}
	return Detection{
		Mode:            mode,
		Preferred:       preferred,
		Engines:         engines,
		BridgeAvailable: bridgeAvailable,
		BridgeDetail:    bridgeDetail,
		BridgePath:      options.BridgePath,
	}
}

func SystemEngine() EngineInfo {
	return systemEngine()
}

func PreferredEngine(options Options) EngineInfo {
	return Detect(options).Preferred
}
