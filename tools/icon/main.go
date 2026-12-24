package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
)

func main() {
	const size = 1024
	imageData := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(imageData, imageData.Bounds(), image.NewUniform(color.Transparent), image.Point{}, draw.Src)
	drawRoundedRect(imageData, image.Rect(64, 64, 960, 960), 210, color.RGBA{R: 49, G: 95, B: 99, A: 255})
	drawRoundedRect(imageData, image.Rect(228, 172, 796, 848), 112, color.RGBA{R: 255, G: 248, B: 232, A: 255})
	drawCircle(imageData, 512, 497, 218, color.RGBA{R: 49, G: 95, B: 99, A: 255})
	drawCircle(imageData, 512, 497, 176, color.RGBA{R: 255, G: 248, B: 232, A: 255})
	drawRoundedRect(imageData, image.Rect(457, 373, 535, 621), 24, color.RGBA{R: 49, G: 95, B: 99, A: 255})
	drawRoundedRect(imageData, image.Rect(509, 448, 674, 520), 24, color.RGBA{R: 49, G: 95, B: 99, A: 255})
	if err := os.MkdirAll("resources", 0o755); err != nil {
		panic(err)
	}
	file, err := os.Create("resources/icon.png")
	if err != nil {
		panic(err)
	}
	defer file.Close()
	if err := png.Encode(file, imageData); err != nil {
		panic(err)
	}
	fmt.Println("wrote resources/icon.png")
}

func drawRoundedRect(img *image.RGBA, rectangle image.Rectangle, radius int, value color.RGBA) {
	for y := rectangle.Min.Y; y < rectangle.Max.Y; y++ {
		for x := rectangle.Min.X; x < rectangle.Max.X; x++ {
			dx := 0
			if x < rectangle.Min.X+radius {
				dx = rectangle.Min.X + radius - x
			} else if x >= rectangle.Max.X-radius {
				dx = x - (rectangle.Max.X - radius - 1)
			}
			dy := 0
			if y < rectangle.Min.Y+radius {
				dy = rectangle.Min.Y + radius - y
			} else if y >= rectangle.Max.Y-radius {
				dy = y - (rectangle.Max.Y - radius - 1)
			}
			if dx*dx+dy*dy <= radius*radius {
				img.SetRGBA(x, y, value)
			}
		}
	}
}

func drawCircle(img *image.RGBA, centerX, centerY, radius int, value color.RGBA) {
	for y := centerY - radius; y <= centerY+radius; y++ {
		for x := centerX - radius; x <= centerX+radius; x++ {
			dx, dy := x-centerX, y-centerY
			if dx*dx+dy*dy <= radius*radius {
				img.SetRGBA(x, y, value)
			}
		}
	}
}
