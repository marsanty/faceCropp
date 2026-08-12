// faceCropp 主入口
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"facecropp/internal/handler"
	"facecropp/internal/processor"
	"facecropp/internal/storage"
)

//go:embed web/*
var webFS embed.FS

//go:embed cascade/facefinder
var cascadeData []byte

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dsn := flag.String("dsn",
		os.Getenv("FACECROPP_DSN"),
		"MySQL DSN，例: root:pass@tcp(127.0.0.1:3306)/facecropp?parseTime=true  也可用环境变量 FACECROPP_DSN")
	uploadDir := flag.String("upload-dir", "./uploads", "上传目录")
	flag.Parse()

	// 初始化处理器（使用内嵌的 cascade）
	proc, err := processor.New(cascadeData)
	if err != nil {
		log.Fatalf("初始化人脸检测器失败: %v", err)
	}

	// 初始化存储
	if *dsn == "" {
		log.Println("警告: 未配置 MySQL DSN，将使用文件系统存储元数据不持久化")
	}
	stor, err := storage.New(*dsn, *uploadDir, "/uploads")
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	defer stor.Close()

	h := handler.New(proc, stor)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	// 静态资源：嵌入的 web 目录
	webRoot, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("嵌入 web 目录失败: %v", err)
	}
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.FileServer(http.FS(webRoot)).ServeHTTP(w, r)
	})
	// 处理 web/ 下其他静态资源
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(webRoot))))

	// 上传目录
	absUpload, _ := filepath.Abs(*uploadDir)
	r.Handle("/uploads/*", http.StripPrefix("/uploads/", http.FileServer(http.Dir(absUpload))))

	// API
	r.Post("/api/process", h.Process)

	log.Printf("faceCropp 服务启动: http://localhost%s", *addr)
	log.Printf("上传目录: %s", absUpload)
	if err := http.ListenAndServe(*addr, r); err != nil {
		log.Fatalf("服务退出: %v", err)
	}
}
