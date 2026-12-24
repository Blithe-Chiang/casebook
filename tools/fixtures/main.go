package main

import (
	"flag"
	"fmt"
	"path/filepath"

	"casebook/internal/testfixture"
)

func main() {
	output := flag.String("out", "testdata/acceptance", "fixture output directory")
	flag.Parse()
	msgPath := filepath.Join(*output, "project-alpha.msg")
	pngPath := filepath.Join(*output, "contract-screenshot.png")
	if err := testfixture.WriteMSG(msgPath); err != nil {
		panic(err)
	}
	if err := testfixture.WritePNG(pngPath); err != nil {
		panic(err)
	}
	fmt.Println(msgPath)
	fmt.Println(pngPath)
}
