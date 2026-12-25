package ocr

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type wechatOCRResponse struct {
	ErrCode     int                     `json:"errcode"`
	OCRResponse []wechatOCRResponseItem `json:"ocr_response"`
}

type wechatOCRResponseItem struct {
	Text string `json:"text"`
}

type wechatHelperRequest struct {
	BridgePath string
	OCRPath    string
	RuntimeDir string
	ImagePath  string
	Engine     EngineInfo
}

type wechatHelperResponse struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Result Result `json:"result,omitempty"`
}

func parseWeChatJSON(data []byte) (string, error) {
	var response wechatOCRResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return "", errors.New("微信 OCR 返回了无法解析的结果")
	}
	if response.ErrCode != 0 {
		return "", fmt.Errorf("微信 OCR 返回错误码 %d", response.ErrCode)
	}
	lines := make([]string, 0, len(response.OCRResponse))
	for _, item := range response.OCRResponse {
		line := strings.TrimSpace(item.Text)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n"), nil
}
