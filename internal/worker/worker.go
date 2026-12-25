package worker

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func Run(jobPath string) int {
	data, err := os.ReadFile(jobPath)
	if err != nil {
		return 2
	}
	var job Job
	if json.Unmarshal(data, &job) != nil {
		return 2
	}

	var result Result
	switch job.Kind {
	case "msg":
		result = processMSG(job.Input)
	case "image":
		result = processImage(job.Input, job.OCR)
	default:
		result = Result{OK: false, ErrorCode: "unsupported", ErrorDetail: "不支持的处理类型"}
	}

	encoded, err := json.Marshal(result)
	if err != nil {
		return 2
	}
	temp := filepath.Join(filepath.Dir(job.Output), "result.tmp")
	if err := os.WriteFile(temp, encoded, 0o600); err != nil {
		return 2
	}
	if err := os.Rename(temp, job.Output); err != nil {
		return 2
	}
	if !result.OK {
		return 1
	}
	return 0
}
