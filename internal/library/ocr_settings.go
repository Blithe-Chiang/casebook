package library

import (
	"errors"
	"path/filepath"
	"strings"
	"time"

	"casebook/internal/config"
	"casebook/internal/ocr"
)

type OCREngineStatus struct {
	ID        string
	Name      string
	Version   string
	Detail    string
	Available bool
}

type OCRChoice struct {
	Mode        string
	Title       string
	Description string
	Available   bool
}

type OCRInfo struct {
	Mode                string
	PreferredEngineID   string
	PreferredEngineName string
	BridgeAvailable     bool
	BridgeDetail        string
	WeChat              ocr.WeChatStatus
	Engines             []OCREngineStatus
	Choices             []OCRChoice
	ReidentifyCount     int
	DifferentEngines    []string
}

type OCRReidentifyImpact struct {
	Count       int
	FromEngines []string
	ToEngine    string
}

func (l *Library) SetOCRMode(mode string) error {
	l.ocrMu.RLock()
	wechatPath := l.ocrWeChat
	l.ocrMu.RUnlock()
	return l.SetOCRSettings(mode, wechatPath)
}

func (l *Library) SetOCRSettings(mode, wechatPath string) error {
	normalized, err := config.NormalizeOCRMode(mode)
	if err != nil {
		return err
	}
	l.ocrMu.Lock()
	l.ocrMode = normalized
	l.ocrWeChat = strings.TrimSpace(wechatPath)
	l.ocrMu.Unlock()
	return nil
}

func (l *Library) OCRInfo() (OCRInfo, error) {
	return l.ocrInfoFor(l.ocrOptions())
}

func (l *Library) PreviewOCRInfo(mode, wechatPath string) (OCRInfo, error) {
	normalized, err := config.NormalizeOCRMode(mode)
	if err != nil {
		return OCRInfo{}, err
	}
	options := l.ocrOptions()
	options.Mode = normalized
	options.WeChatPath = wechatPath
	return l.ocrInfoFor(options)
}

func (l *Library) ocrInfoFor(options ocr.Options) (OCRInfo, error) {
	detection := ocr.Detect(options)
	info := OCRInfo{
		Mode:                detection.Mode,
		PreferredEngineID:   detection.Preferred.ID,
		PreferredEngineName: detection.Preferred.Name,
		BridgeAvailable:     detection.BridgeAvailable,
		BridgeDetail:        detection.BridgeDetail,
		WeChat:              detection.WeChat,
		Engines:             make([]OCREngineStatus, 0, len(detection.Engines)),
	}
	for _, engine := range detection.Engines {
		status := OCREngineStatus{
			ID:        engine.ID,
			Name:      engine.Name,
			Version:   engine.Version,
			Detail:    engine.Detail,
			Available: engine.Available,
		}
		info.Engines = append(info.Engines, status)
	}
	if len(info.Engines) == 1 {
		info.Mode = config.OCRModeSystem
	}
	info.Choices = ocrChoices(info.Engines)
	count, engines, err := l.differentOCREngines(detection.Preferred.ID)
	if err != nil {
		return OCRInfo{}, err
	}
	info.ReidentifyCount = count
	info.DifferentEngines = engines
	return info, nil
}

func ocrChoices(engines []OCREngineStatus) []OCRChoice {
	if len(engines) == 1 {
		engine := engines[0]
		return []OCRChoice{{
			Mode:        config.OCRModeSystem,
			Title:       engine.Name,
			Description: engine.Detail,
			Available:   engine.Available,
		}}
	}
	systemName := "Windows 自带 OCR"
	systemDetail := "使用 Windows 已安装的 OCR 语言包。"
	autoDetail := "未检测到可用的微信 OCR，将使用 Windows 自带 OCR。"
	for _, engine := range engines {
		switch {
		case engine.ID == ocr.EngineWindowsOCR:
			systemName = engine.Name
			systemDetail = engine.Detail
		case engine.ID == ocr.EngineWeChatOCR && engine.Available:
			label := engine.Version
			if label == "" {
				label = engine.Name
			}
			autoDetail = "当前优先：" + label + "；不可用或失败时回退 Windows 自带 OCR。"
		}
	}
	return []OCRChoice{
		{
			Mode:        config.OCRModeSystem,
			Title:       systemName,
			Description: systemDetail,
			Available:   true,
		},
		{
			Mode:        config.OCRModeAuto,
			Title:       "自动（优先微信 OCR）",
			Description: autoDetail,
			Available:   true,
		},
	}
}

func (l *Library) ocrOptions() ocr.Options {
	l.ocrMu.RLock()
	mode := l.ocrMode
	wechatPath := l.ocrWeChat
	l.ocrMu.RUnlock()
	bridgePath := ""
	if l.executable != "" {
		bridgePath = filepath.Join(filepath.Dir(l.executable), "wcocr.dll")
	}
	return ocr.Options{Mode: mode, BridgePath: bridgePath, WeChatPath: wechatPath}
}

func (l *Library) differentOCREngines(preferred string) (int, []string, error) {
	rows, err := l.catalog.Query(`
		SELECT ocr_engine, COUNT(*)
		FROM items
		WHERE kind = ? AND status = ? AND missing = 0 AND ocr_engine != ?
			AND refresh_status NOT IN (?, ?)
		GROUP BY ocr_engine
		ORDER BY COUNT(*) DESC, ocr_engine ASC`,
		KindImage, StatusReady, preferred, StatusQueued, StatusProcessing)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	total := 0
	var engines []string
	seen := map[string]bool{}
	for rows.Next() {
		var engine string
		var count int
		if err := rows.Scan(&engine, &count); err != nil {
			return 0, nil, err
		}
		total += count
		name := ocrEngineName(engine)
		if name != "" && !seen[name] {
			seen[name] = true
			engines = append(engines, name)
		}
	}
	return total, engines, rows.Err()
}

func (l *Library) ReidentifyImages() (OCRReidentifyImpact, error) {
	preferred := ocr.PreferredEngine(l.ocrOptions())
	count, engines, err := l.differentOCREngines(preferred.ID)
	if err != nil {
		return OCRReidentifyImpact{}, err
	}
	impact := OCRReidentifyImpact{Count: count, FromEngines: engines, ToEngine: preferred.Name}
	if count == 0 {
		return impact, nil
	}
	result, err := l.catalog.Exec(`
		UPDATE items
		SET refresh_status = ?, refresh_error_code = '', refresh_error_detail = '', updated_at = ?
		WHERE kind = ? AND status = ? AND missing = 0 AND ocr_engine != ?
			AND refresh_status NOT IN (?, ?)`,
		StatusQueued, time.Now().Unix(), KindImage, StatusReady, preferred.ID,
		StatusQueued, StatusProcessing)
	if err != nil {
		return OCRReidentifyImpact{}, err
	}
	affected, _ := result.RowsAffected()
	impact.Count = int(affected)
	l.signalKick()
	l.notifyChange()
	return impact, nil
}

func (l *Library) ReidentifyImage(id string) error {
	result, err := l.catalog.Exec(`
		UPDATE items
		SET refresh_status = ?, refresh_error_code = '', refresh_error_detail = '', updated_at = ?
		WHERE id = ? AND kind = ? AND status = ? AND missing = 0
			AND refresh_status NOT IN (?, ?)`,
		StatusQueued, time.Now().Unix(), id, KindImage, StatusReady,
		StatusQueued, StatusProcessing)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return errors.New("该图片当前不在可重新识别状态")
	}
	l.signalKick()
	l.notifyChange()
	return nil
}

func ocrEngineName(engine string) string {
	switch engine {
	case ocr.EngineWindowsOCR:
		return "Windows 自带 OCR"
	case ocr.EngineWeChatOCR:
		return "微信 OCR"
	case ocr.EngineAppleVision:
		return "macOS 系统文字识别"
	case ocr.EngineUnsupported:
		return "系统 OCR"
	case "":
		return "尚未记录 OCR 引擎"
	default:
		return engine
	}
}
