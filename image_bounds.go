package main

import (
	"bytes"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/webp"
)

// Admission limits for one composer image. They match the attachment-local defaults:
// 64_000_000 decoded pixels, and neither side above 8192.
const (
	maxImagePixels    = 64_000_000
	maxImageDimension = 8192
)

// imageLimitError reports the Harness composer message for a raster that cannot
// be admitted. An empty string means the bytes decode and fit both limits.
func imageLimitError(data []byte, mime string) string {
	cfg, err := decodeImageConfig(data, mime)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return "仅支持 PNG、JPG、WebP、GIF 格式的图片"
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return "图片分辨率过大，请压缩后重试"
	}
	if cfg.Width > maxImageDimension || cfg.Height > maxImageDimension {
		return "图片宽高不能超过 8192px，请缩小后重试"
	}
	if err := decodeImage(data, mime); err != nil {
		return "仅支持 PNG、JPG、WebP、GIF 格式的图片"
	}
	return ""
}

func decodeImageConfig(data []byte, mime string) (image.Config, error) {
	r := bytes.NewReader(data)
	switch mime {
	case "image/png":
		return png.DecodeConfig(r)
	case "image/jpeg":
		return jpeg.DecodeConfig(r)
	case "image/gif":
		return gif.DecodeConfig(r)
	case "image/webp":
		return webp.DecodeConfig(r)
	default:
		return image.Config{}, bytes.ErrTooLarge
	}
}

func decodeImage(data []byte, mime string) error {
	r := bytes.NewReader(data)
	var err error
	switch mime {
	case "image/png":
		_, err = png.Decode(r)
	case "image/jpeg":
		_, err = jpeg.Decode(r)
	case "image/gif":
		_, err = gif.Decode(r)
	case "image/webp":
		_, err = webp.Decode(r)
	default:
		err = bytes.ErrTooLarge
	}
	return err
}
