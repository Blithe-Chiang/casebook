//go:build !darwin && !windows

package ocr

import "errors"

func recognize(string) (string, error) {
	return "", errors.New("当前平台没有可用的系统 OCR")
}
