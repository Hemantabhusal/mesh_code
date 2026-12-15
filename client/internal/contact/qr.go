package contact

import (
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"

	"github.com/makiuchi-d/gozxing"
	qrcodereader "github.com/makiuchi-d/gozxing/qrcode"
	qrcodewriter "github.com/skip2/go-qrcode"
)

const qrImageSize = 512

func WriteQRImage(path string, card Card) error {
	payload, err := card.Marshal()
	if err != nil {
		return err
	}
	encoded, err := qrcodewriter.Encode(string(payload), qrcodewriter.Medium, qrImageSize)
	if err != nil {
		return fmt.Errorf("encode contact QR image: %w", err)
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		return fmt.Errorf("write contact QR image: %w", err)
	}
	return nil
}

func ReadQRImage(path string) (Card, error) {
	file, err := os.Open(path)
	if err != nil {
		return Card{}, fmt.Errorf("open QR image: %w", err)
	}
	defer file.Close()

	return ReadQRImageFromReader(file)
}

func ReadQRImageFromReader(reader io.Reader) (Card, error) {
	if reader == nil {
		return Card{}, errors.New("QR image reader is required")
	}

	decodedImage, _, err := image.Decode(reader)
	if err != nil {
		return Card{}, fmt.Errorf("decode QR image: %w", err)
	}
	source := gozxing.NewLuminanceSourceFromImage(decodedImage)
	bitmap, err := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(source))
	if err != nil {
		return Card{}, fmt.Errorf("prepare QR image: %w", err)
	}
	result, err := qrcodereader.NewQRCodeReader().Decode(bitmap, nil)
	if err != nil {
		return Card{}, fmt.Errorf("read QR code from image: %w", err)
	}
	return Parse([]byte(result.GetText()))
}
