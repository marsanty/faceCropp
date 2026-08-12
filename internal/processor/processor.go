// Package processor 负责图片处理：白平衡、人脸检测、裁剪、缩放
package processor

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"

	"github.com/disintegration/imaging"
	"github.com/esimov/pigo/core"
)

// 目标输出尺寸
const (
	TargetWidth  = 900
	TargetHeight = 1200
)

// FaceResult 人脸检测结果
type FaceResult struct {
	X, Y, W, H int    // 人脸框
	HasFace    bool
}

// ProcessResult 完整处理结果
type ProcessResult struct {
	OriginalImage image.Image // 白平衡后的原图（用于裁剪）
	CroppedImage image.Image // 900x1200 切片
	Face         FaceResult
	Brightness   float64 // 0-255
}

// Processor 处理图片的处理器
type Processor struct {
	detector *pigo.Pigo
}

// New 创建处理器并加载 pigo 人脸检测模型
// cascadeData: pigo facefinder 二进制数据
func New(cascadeData []byte) (*Processor, error) {
	if len(cascadeData) == 0 {
		return nil, errors.New("cascade 数据为空")
	}
	p := pigo.NewPigo()
	detector, err := p.Unpack(cascadeData)
	if err != nil {
		return nil, fmt.Errorf("解析 cascade 文件失败: %w", err)
	}
	return &Processor{detector: detector}, nil
}

// Process 完整处理流程：解码 -> 白平衡 -> 检测人脸 -> 裁剪 -> 缩放到 900x1200
func (p *Processor) Process(data []byte) (*ProcessResult, error) {
	if len(data) == 0 {
		return nil, errors.New("图片数据为空")
	}

	// 解码
	reader := bytes.NewReader(data)
	img, _, err := image.Decode(reader)
	if err != nil {
		return nil, errors.New("图片解码失败，仅支持 JPEG/PNG: " + err.Error())
	}

	// 白平衡 + 亮度校正
	img = WhiteBalance(img)
	brightness := AverageBrightness(img)
	img = AutoGamma(img, brightness)

	// 检测人脸
	face := p.detectFace(img)

	result := &ProcessResult{
		OriginalImage: img,
		Face:         face,
		Brightness:   brightness,
	}

	// 裁剪到 900x1200
	if face.HasFace {
		result.CroppedImage = CropFace(img, face.X, face.Y, face.W, face.H)
	} else {
		// 没检测到脸时按中心裁剪
		bounds := img.Bounds()
		result.CroppedImage = CropFace(img,
			bounds.Dx()/2, bounds.Dy()/2, bounds.Dx()/4, bounds.Dy()/4)
	}

	return result, nil
}

// detectFace 使用 pigo 检测最大人脸
func (p *Processor) detectFace(img image.Image) FaceResult {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()

	// 转换为 pigo 需要的灰度像素数组
	pixels := make([]byte, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.GrayModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.Gray)
			pixels[y*w+x] = c.Y
		}
	}

	minSize := int(math.Min(float64(w), float64(h)) / 8)
	if minSize < 20 {
		minSize = 20
	}
	maxSize := int(math.Max(float64(w), float64(h)))
	cascadeParams := pigo.CascadeParams{
		MinSize:     minSize,
		MaxSize:     maxSize,
		ShiftFactor: 0.1,
		ScaleFactor: 1.1,
		ImageParams: pigo.ImageParams{
			Pixels: pixels,
			Rows:   h,
			Cols:   w,
			Dim:    w,
		},
	}

	dets := p.detector.RunCascade(cascadeParams, 0.0)
	dets = p.detector.ClusterDetections(dets, 0.2)

	if len(dets) == 0 {
		return FaceResult{HasFace: false}
	}

	// 选最大的脸（且检测分数 > 5.0）
	var best pigo.Detection
	maxArea := 0.0
	for _, d := range dets {
		if d.Q > 5.0 && float64(d.Scale)*float64(d.Scale) > maxArea {
			maxArea = float64(d.Scale) * float64(d.Scale)
			best = d
		}
	}
	if maxArea == 0 {
		return FaceResult{HasFace: false}
	}

	// d.Row/d.Col/d.Scale 是中心点坐标和半径
	return FaceResult{
		X:      best.Col - best.Scale/2,
		Y:      best.Row - best.Scale/2,
		W:      best.Scale,
		H:      best.Scale,
		HasFace: true,
	}
}

// AverageBrightness 计算图片平均亮度 (0-255)
func AverageBrightness(img image.Image) float64 {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w == 0 || h == 0 {
		return 128
	}

	// 采样以加速：最多取 100x100
	stepX := int(math.Max(1, float64(w/100)))
	stepY := int(math.Max(1, float64(h/100)))
	var sum float64
	var count int
	for y := 0; y < h; y += stepY {
		for x := 0; x < w; x += stepX {
			c := color.GrayModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.Gray)
			sum += float64(c.Y)
			count++
		}
	}
	if count == 0 {
		return 128
	}
	return sum / float64(count)
}

// WhiteBalance 简单灰度世界白平衡算法
// 计算平均 R/G/B，按比例拉伸使三个通道平均值接近
func WhiteBalance(src image.Image) image.Image {
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w == 0 || h == 0 {
		return src
	}

	stepX := int(math.Max(1, float64(w/100)))
	stepY := int(math.Max(1, float64(h/100)))

	var sumR, sumG, sumB float64
	var count int
	for y := 0; y < h; y += stepY {
		for x := 0; x < w; x += stepX {
			r, g, b, _ := src.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			sumR += float64(r) / 257.0
			sumG += float64(g) / 257.0
			sumB += float64(b) / 257.0
			count++
		}
	}
	if count == 0 {
		return src
	}

	avgR := sumR / float64(count)
	avgG := sumG / float64(count)
	avgB := sumB / float64(count)
	avg := (avgR + avgG + avgB) / 3.0
	if avg == 0 {
		return src
	}

	// 各通道按平均灰度做缩放
	gainR := avg / avgR
	gainG := avg / avgG
	gainB := avg / avgB

	dst := imaging.Clone(src)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, a := src.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			nr := clampFloat(float64(r)/257.0 * gainR)
			ng := clampFloat(float64(g)/257.0 * gainG)
			nb := clampFloat(float64(b)/257.0 * gainB)
			dst.Set(bounds.Min.X+x, bounds.Min.Y+y, color.NRGBA{
				R: uint8(nr),
				G: uint8(ng),
				B: uint8(nb),
				A: uint8(a / 257.0),
			})
		}
	}
	return dst
}

// AutoGamma 根据亮度自动做 Gamma 校正
// 过暗 (brightness<80) 用 gamma<1 提亮；过亮 (brightness>180) 用 gamma>1 压暗
func AutoGamma(src image.Image, brightness float64) image.Image {
	target := 128.0
	if math.Abs(brightness-target) < 15 {
		return src
	}
	// 简单线性映射：偏暗给 0.6-1.0，偏亮给 1.0-1.6
	var gamma float64
	if brightness < target {
		gamma = 0.5 + (brightness/target)*0.5 // 范围 [0.5, 1.0)
	} else {
		gamma = 1.0 + (brightness-target)/target // 范围 >1.0
	}
	if gamma < 0.4 {
		gamma = 0.4
	}
	if gamma > 2.0 {
		gamma = 2.0
	}
	return imaging.AdjustGamma(src, gamma)
}

// CropFace 以人脸框为中心，按目标 3:4 比例扩展裁剪，再缩放到 900x1200
func CropFace(src image.Image, faceX, faceY, faceW, faceH int) image.Image {
	bounds := src.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()

	// 人脸中心
	cx := faceX + faceW/2
	cy := faceY + faceH/2

	// 按目标比例 3:4 计算裁剪框
	// 裁剪框高度 = 脸高度 * 4 (包含额头到下巴及一点肩部)
	cropH := faceH * 4
	cropW := cropH * TargetWidth / TargetHeight

	// 确保不超过原图
	if cropW > srcW {
		cropW = srcW
		cropH = cropW * TargetHeight / TargetWidth
	}
	if cropH > srcH {
		cropH = srcH
		cropW = cropH * TargetWidth / TargetHeight
	}

	// 计算左上角
	left := cx - cropW/2
	top := cy - cropH/2

	// 边界修正
	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}
	if left+cropW > srcW {
		left = srcW - cropW
		if left < 0 {
			left = 0
			cropW = srcW
		}
	}
	if top+cropH > srcH {
		top = srcH - cropH
		if top < 0 {
			top = 0
			cropH = srcH
		}
	}

	// 裁剪到 cropW x cropH
	cropRect := image.Rect(left, top, left+cropW, top+cropH)
	cropped := imaging.Crop(src, cropRect)

	// 缩放到 900x1200（Lanczos 高质量）
	return imaging.Resize(cropped, TargetWidth, TargetHeight, imaging.Lanczos)
}

func clampFloat(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}
