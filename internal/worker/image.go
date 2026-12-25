package worker

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"casebook/internal/ocr"
)

const (
	maxImageBytes = 100 << 20
	maxImageSide  = 20000
	maxImageArea  = 120_000_000
)

func processImage(path string, options ocr.Options) Result {
	info, err := os.Stat(path)
	if err != nil {
		return Result{OK: false, ErrorCode: "file-missing", ErrorDetail: "无法读取原文件"}
	}
	if info.Size() > maxImageBytes {
		return Result{OK: false, ErrorCode: "file-too-large", ErrorDetail: "图片超过 100 MiB 安全上限"}
	}
	file, err := os.Open(path)
	if err != nil {
		return Result{OK: false, ErrorCode: "file-unreadable", ErrorDetail: "无法读取原文件"}
	}
	config, format, err := image.DecodeConfig(file)
	file.Close()
	if err != nil || (format != "png" && format != "jpeg") {
		return Result{OK: false, ErrorCode: "image-invalid", ErrorDetail: "文件内容不是有效的 PNG 或 JPEG 图片"}
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxImageSide || config.Height > maxImageSide {
		return Result{OK: false, ErrorCode: "image-too-large", ErrorDetail: "图片尺寸超过安全上限"}
	}
	if int64(config.Width)*int64(config.Height) > maxImageArea {
		return Result{OK: false, ErrorCode: "image-too-large", ErrorDetail: "图片像素总量超过安全上限"}
	}

	recognized, err := ocr.RecognizeWithOptions(path, options)
	if err != nil {
		detail := err.Error()
		if detail == "" {
			detail = "OCR 未能处理该图片"
		}
		return Result{OK: false, ErrorCode: "ocr-failed", ErrorDetail: detail}
	}
	return Result{
		OK:           true,
		Title:        filepathBase(path),
		OCRText:      limitText(cleanText(recognized.Text), maxExtractedRunes),
		OCREngine:    recognized.Engine,
		OCRVersion:   recognized.EngineVersion,
		OCRSignature: recognized.Signature,
	}
}
