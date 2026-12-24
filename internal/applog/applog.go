package applog

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

var currentPath string

func Setup(version string) (func() error, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.SetOutput(io.Discard)
		return nil, err
	}
	dir = filepath.Join(dir, "Casebook", "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.SetOutput(io.Discard)
		return nil, err
	}
	currentPath = filepath.Join(dir, "casebook.log")
	file, err := os.OpenFile(currentPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		log.SetOutput(io.Discard)
		return nil, err
	}
	log.SetOutput(file)
	log.SetFlags(log.Ldate | log.Ltime | log.LUTC)
	Printf("Casebook %s 启动", version)
	return file.Close, nil
}

func Path() string {
	return currentPath
}

func Printf(format string, args ...any) {
	log.Printf(format, args...)
}

func Fatalf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	log.Print(message)
	os.Exit(1)
}
