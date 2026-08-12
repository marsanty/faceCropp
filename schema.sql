-- faceCropp 数据库表结构
-- 使用: mysql -u root -p < schema.sql

CREATE DATABASE IF NOT EXISTS facecropp
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_unicode_ci;

USE facecropp;

CREATE TABLE IF NOT EXISTS face_images (
  id             BIGINT AUTO_INCREMENT PRIMARY KEY,
  original_path  VARCHAR(255) NOT NULL COMMENT '原始图片相对路径',
  cropped_path   VARCHAR(255) NOT NULL COMMENT '裁剪后 900x1200 图片相对路径',
  face_x         INT NOT NULL DEFAULT 0 COMMENT '人脸框 X 坐标',
  face_y         INT NOT NULL DEFAULT 0 COMMENT '人脸框 Y 坐标',
  face_w         INT NOT NULL DEFAULT 0 COMMENT '人脸框宽度',
  face_h         INT NOT NULL DEFAULT 0 COMMENT '人脸框高度',
  brightness     FLOAT NOT NULL DEFAULT 0  COMMENT '原图平均亮度 0-255',
  width          INT NOT NULL DEFAULT 0   COMMENT '裁剪图宽度',
  height         INT NOT NULL DEFAULT 0   COMMENT '裁剪图高度',
  created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='面部识别切图记录';
