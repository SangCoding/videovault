package utils

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"time"
)

// ErrProbeToolMissing 表示系统未安装 ffprobe
var ErrProbeToolMissing = errors.New("ffprobe not found")

// VideoMeta 视频元数据
type VideoMeta struct {
	Duration float64
	Width    int
	Height   int
	Codec    string
	HasVideo bool
}

type probeStream struct {
	CodecType string `json:"codec_type"`
	CodecName string `json:"codec_name"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Duration  string `json:"duration"`
}

type probeFormat struct {
	Duration string `json:"duration"`
	Format   string `json:"format_name"`
}

type probeOutput struct {
	Streams []probeStream `json:"streams"`
	Format  probeFormat   `json:"format"`
}

func parseSeconds(s string) float64 {
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// ProbeVideo 调用 ffprobe 读取元数据，带超时，参数以数组传递。
func ProbeVideo(filePath string, timeout time.Duration) (VideoMeta, error) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return VideoMeta{}, ErrProbeToolMissing
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		"--",
		filePath,
	)
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return VideoMeta{}, fmt.Errorf("ffprobe timeout after %s", timeout)
		}
		return VideoMeta{}, fmt.Errorf("ffprobe failed: %v", err)
	}

	var parsed probeOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return VideoMeta{}, fmt.Errorf("ffprobe json decode: %v", err)
	}

	meta := VideoMeta{Duration: parseSeconds(parsed.Format.Duration)}
	for _, s := range parsed.Streams {
		if s.CodecType != "video" {
			continue
		}
		meta.HasVideo = true
		meta.Width = s.Width
		meta.Height = s.Height
		meta.Codec = s.CodecName
		if meta.Duration == 0 {
			meta.Duration = parseSeconds(s.Duration)
		}
		break
	}
	return meta, nil
}

// HasFFmpeg 检查 ffmpeg 是否可用
func HasFFmpeg() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}

// HasFFprobe 检查 ffprobe 是否可用
func HasFFprobe() bool {
	_, err := exec.LookPath("ffprobe")
	return err == nil
}
