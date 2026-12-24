package testfixture

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/nlink-jp/mailparse/msgtest"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func WriteMSG(path string) error {
	return WriteMSGWith(path, "Project Alpha contract review", "Please review the contract amount and payment schedule. CASEBOOK_MAIL_TOKEN_2026")
}

func WriteMSGWith(path, subject, body string) error {
	message := msgtest.Message(
		[]msgtest.Prop{
			msgtest.P(msgtest.PidTagSubject, subject),
			msgtest.P(msgtest.PidTagSenderName, "Alice Example"),
			msgtest.P(msgtest.PidTagSenderSMTPAddress, "alice@example.test"),
			msgtest.P(msgtest.PidTagDisplayTo, "Bob Example"),
			msgtest.P(msgtest.PidTagClientSubmitTime, time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)),
			msgtest.P(msgtest.PidTagBody, body),
		},
		msgtest.Recipient(0,
			msgtest.P(msgtest.PidTagRecipientType, msgtest.RecipientTo),
			msgtest.P(msgtest.PidTagDisplayName, "Bob Example"),
			msgtest.P(msgtest.PidTagSMTPAddress, "bob@example.test"),
		),
		msgtest.Attachment(0, []msgtest.Prop{
			msgtest.P(msgtest.PidTagAttachFilename, "private-attachment-body.txt"),
			msgtest.P(msgtest.PidTagAttachMimeTag, "application/octet-stream"),
			msgtest.P(msgtest.PidTagAttachMethod, msgtest.AttachByValue),
			msgtest.P(msgtest.PidTagAttachDataBinary, []byte("ATTACHMENT_ONLY_SECRET")),
		}),
	)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, message, 0o600)
}

func WritePNG(path string) error {
	source := image.NewRGBA(image.Rect(0, 0, 330, 76))
	draw.Draw(source, source.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	face := basicfont.Face7x13
	drawer := font.Drawer{
		Dst:  source,
		Src:  image.NewUniform(color.Black),
		Face: face,
		Dot:  fixed.P(12, 28),
	}
	drawer.DrawString("CASEBOOK OCR 2026")
	drawer.Dot = fixed.P(12, 54)
	drawer.DrawString("Contract amount 1280000")

	target := image.NewRGBA(image.Rect(0, 0, 1320, 304))
	xdraw.NearestNeighbor.Scale(target, target.Bounds(), source, source.Bounds(), draw.Src, nil)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(file, target); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
