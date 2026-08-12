// Package storage 负责 MySQL 元数据与文件系统存储
package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// Record 单条记录
type Record struct {
	ID           int64
	OriginalPath string
	CroppedPath  string
	FaceX        int
	FaceY        int
	FaceW        int
	FaceH        int
	Brightness   float64
	Width        int
	Height       int
	CreatedAt    time.Time
}

// Storage 存储器
type Storage struct {
	db        *sql.DB
	uploadDir string // 上传根目录 (绝对路径)
	urlPrefix string // URL 前缀，例如 /uploads
}

// New 创建存储器并连接 MySQL
// dsn: 如 root:pass@tcp(127.0.0.1:3306)/facecropp?parseTime=true
func New(dsn, uploadDir, urlPrefix string) (*Storage, error) {
	if dsn == "" {
		return nil, errors.New("MySQL DSN 为空")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开 MySQL 失败: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(3)
	db.SetConnMaxLifetime(time.Hour)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("连接 MySQL 失败: %w", err)
	}

	// 确保目录存在
	absDir, err := filepath.Abs(uploadDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建上传目录失败: %w", err)
	}

	return &Storage{
		db:        db,
		uploadDir: absDir,
		urlPrefix: urlPrefix,
	}, nil
}

// SaveImage 将字节写入 uploads 目录，返回相对路径
// ext: 文件扩展名如 ".jpg"
func (s *Storage) SaveImage(data []byte, ext string) (relPath string, urlPath string, err error) {
	if ext == "" {
		ext = ".jpg"
	}
	filename := fmt.Sprintf("%d-%s%s", time.Now().UnixNano(), randString(6), ext)
	absPath := filepath.Join(s.uploadDir, filename)
	if err := os.WriteFile(absPath, data, 0o644); err != nil {
		return "", "", err
	}
	relPath = "uploads/" + filename
	urlPath = s.urlPrefix + "/" + filename
	return relPath, urlPath, nil
}

// InsertRecord 写入 MySQL
func (s *Storage) InsertRecord(r Record) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO face_images
		 (original_path, cropped_path, face_x, face_y, face_w, face_h, brightness, width, height)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.OriginalPath, r.CroppedPath, r.FaceX, r.FaceY, r.FaceW, r.FaceH,
		r.Brightness, r.Width, r.Height,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Close 关闭数据库
func (s *Storage) Close() error {
	return s.db.Close()
}

var randChars = []byte("abcdefghijklmnopqrstuvwxyz0123456789")

func randString(n int) string {
	now := time.Now().UnixNano()
	b := make([]byte, n)
	for i := 0; i < n; i++ {
		now = (now*1664525 + 1013904223) & 0x7fffffff
		b[i] = randChars[int(now)%len(randChars)]
	}
	return string(b)
}
