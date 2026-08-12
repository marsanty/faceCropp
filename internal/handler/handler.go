// Package handler 实现 HTTP 接口
package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/disintegration/imaging"

	"facecropp/internal/processor"
	"facecropp/internal/storage"
)

// Handler HTTP 处理器
type Handler struct {
	proc *processor.Processor
	stor *storage.Storage
	// 限制上传大小 20MB
	maxBodySize int64
}

// New 创建 handler
func New(proc *processor.Processor, stor *storage.Storage) *Handler {
	return &Handler{
		proc:        proc,
		stor:        stor,
		maxBodySize: 20 << 20,
	}
}

// processResponse API 返回结构
type processResponse struct {
	Success     bool    `json:"success"`
	Message     string  `json:"message,omitempty"`
	OriginalURL string  `json:"original_url,omitempty"`
	CroppedURL  string  `json:"cropped_url,omitempty"`
	FaceX       int     `json:"face_x"`
	FaceY       int     `json:"face_y"`
	FaceW       int     `json:"face_w"`
	FaceH       int     `json:"face_h"`
	HasFace     bool    `json:"has_face"`
	Brightness  float64 `json:"brightness"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
}

// Process 处理上传的图片（multipart/form-data，字段名 image）
// 或 JSON base64（字段 image base64 字符串）
func (h *Handler) Process(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	r.Body = http.MaxBytesReader(w, r.Body, h.maxBodySize)

	var data []byte
	var err error

	ct := r.Header.Get("Content-Type")
	switch {
	case contains(ct, "multipart/form-data"):
		data, err = readMultipart(r)
	case contains(ct, "application/json"):
		data, err = readJSONBase64(r)
	default:
		data, err = readRaw(r)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, processResponse{
			Success: false,
			Message: "读取图片失败: " + err.Error(),
		})
		return
	}

	// 处理
	result, err := h.proc.Process(data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, processResponse{
			Success: false,
			Message: "图片处理失败: " + err.Error(),
		})
		return
	}

	// 编码原图 (JPEG)
	var origBuf bytes.Buffer
	if err := imaging.Encode(&origBuf, result.OriginalImage, imaging.JPEG, imaging.JPEGQuality(90)); err != nil {
		writeJSON(w, http.StatusInternalServerError, processResponse{
			Success: false,
			Message: "编码原图失败: " + err.Error(),
		})
		return
	}

	// 编码切片
	var cropBuf bytes.Buffer
	if err := imaging.Encode(&cropBuf, result.CroppedImage, imaging.JPEG, imaging.JPEGQuality(92)); err != nil {
		writeJSON(w, http.StatusInternalServerError, processResponse{
			Success: false,
			Message: "编码切片失败: " + err.Error(),
		})
		return
	}

	// 保存文件
	origRel, origURL, err := h.stor.SaveImage(origBuf.Bytes(), ".jpg")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, processResponse{
			Success: false,
			Message: "保存原图失败: " + err.Error(),
		})
		return
	}
	cropRel, cropURL, err := h.stor.SaveImage(cropBuf.Bytes(), ".jpg")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, processResponse{
			Success: false,
			Message: "保存切片失败: " + err.Error(),
		})
		return
	}

	// 写入数据库
	cropBounds := result.CroppedImage.Bounds()
	_, err = h.stor.InsertRecord(storage.Record{
		OriginalPath: origRel,
		CroppedPath:  cropRel,
		FaceX:        result.Face.X,
		FaceY:        result.Face.Y,
		FaceW:        result.Face.W,
		FaceH:        result.Face.H,
		Brightness:   result.Brightness,
		Width:        cropBounds.Dx(),
		Height:       cropBounds.Dy(),
	})
	if err != nil {
		// 即使 DB 失败也返回图片，因为文件已存
		writeJSON(w, http.StatusOK, processResponse{
			Success:     true,
			OriginalURL: origURL,
			CroppedURL:  cropURL,
			FaceX:       result.Face.X,
			FaceY:       result.Face.Y,
			FaceW:       result.Face.W,
			FaceH:       result.Face.H,
			HasFace:     result.Face.HasFace,
			Brightness:  result.Brightness,
			Width:       cropBounds.Dx(),
			Height:      cropBounds.Dy(),
			Message:     "处理成功但元数据写入失败: " + err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, processResponse{
		Success:     true,
		OriginalURL: origURL,
		CroppedURL:  cropURL,
		FaceX:       result.Face.X,
		FaceY:       result.Face.Y,
		FaceW:       result.Face.W,
		FaceH:       result.Face.H,
		HasFace:     result.Face.HasFace,
		Brightness:  result.Brightness,
		Width:       cropBounds.Dx(),
		Height:      cropBounds.Dy(),
	})
}

func readMultipart(r *http.Request) ([]byte, error) {
	// 限制 20MB
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		return nil, err
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		return nil, errors.New("未找到 image 字段")
	}
	defer file.Close()
	return io.ReadAll(file)
}

type jsonReq struct {
	Image    string `json:"image"`     // base64 (带或不带 data:前缀)
	ImageB64 string `json:"image_b64"` // 兼容字段
}

func readJSONBase64(r *http.Request) ([]byte, error) {
	var req jsonReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, err
	}
	b64 := req.Image
	if b64 == "" {
		b64 = req.ImageB64
	}
	if b64 == "" {
		return nil, errors.New("JSON 中未提供 image base64")
	}
	// 去除 data:image/...;base64, 前缀
	if i := indexStr(b64, ","); i >= 0 && contains(b64[:i], "base64") {
		b64 = b64[i+1:]
	}
	return base64Decode(b64)
}

func readRaw(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}

// --- 工具函数 ---

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || indexStr(s, substr) >= 0)
}

func indexStr(s, substr string) int {
	if len(substr) == 0 {
		return 0
	}
	if len(s) < len(substr) {
		return -1
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		match := true
		for j := 0; j < len(substr); j++ {
			if s[i+j] != substr[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// 简单 base64 解码（避免引用额外包）
func base64Decode(s string) ([]byte, error) {
	if len(s) == 0 {
		return nil, errors.New("空 base64")
	}
	// 用标准库
	return stdBase64Decode(s)
}

// strconv/int 相关辅助
var _ = strconv.Itoa
var _ = fmt.Sprintf
