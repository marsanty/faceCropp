// faceCropp 前端逻辑
(function () {
  'use strict';

  var $ = function (id) { return document.getElementById(id); };

  var state = {
    file: null,         // 当前选择的 File 对象
    capturedBlob: null  // 拍照得到的 Blob
  };

  // ---- Tab 切换 ----
  document.querySelectorAll('.tab-btn').forEach(function (btn) {
    btn.addEventListener('click', function () {
      document.querySelectorAll('.tab-btn').forEach(function (b) { b.classList.remove('active'); });
      document.querySelectorAll('.tab-panel').forEach(function (p) { p.classList.remove('active'); });
      btn.classList.add('active');
      $('tab-' + btn.dataset.tab).classList.add('active');
      // 切走 camera 时关闭摄像头
      if (btn.dataset.tab !== 'camera') stopCamera();
    });
  });

  // ---- 上传 ----
  var dropzone = $('dropzone');
  var fileInput = $('fileInput');
  var uploadBtn = $('uploadBtn');

  dropzone.addEventListener('click', function () { fileInput.click(); });
  fileInput.addEventListener('change', function () {
    if (fileInput.files.length) setFile(fileInput.files[0]);
  });

  ['dragenter', 'dragover'].forEach(function (ev) {
    dropzone.addEventListener(ev, function (e) {
      e.preventDefault();
      dropzone.classList.add('dragover');
    });
  });
  ['dragleave', 'drop'].forEach(function (ev) {
    dropzone.addEventListener(ev, function (e) {
      e.preventDefault();
      dropzone.classList.remove('dragover');
    });
  });
  dropzone.addEventListener('drop', function (e) {
    if (e.dataTransfer.files.length) setFile(e.dataTransfer.files[0]);
  });

  function setFile(file) {
    if (!/^image\/(jpeg|png)$/.test(file.type)) {
      showError('仅支持 JPEG / PNG 格式');
      return;
    }
    if (file.size > 20 * 1024 * 1024) {
      showError('文件大小不能超过 20MB');
      return;
    }
    state.file = file;
    state.capturedBlob = null;
    uploadBtn.disabled = false;
    dropzone.querySelector('p').textContent = file.name + ' (' + formatSize(file.size) + ')';
  }

  uploadBtn.addEventListener('click', function () {
    if (state.file) uploadFile(state.file);
  });

  // ---- 摄像头 ----
  var video = $('video');
  var captureCanvas = $('capture');
  var startCamBtn = $('startCamBtn');
  var snapBtn = $('snapBtn');
  var cameraStatus = $('cameraStatus');
  var stream = null;

  startCamBtn.addEventListener('click', function () {
    if (stream) {
      stopCamera();
      return;
    }
    startCamera();
  });

  snapBtn.addEventListener('click', function () {
    if (!stream) return;
    var w = video.videoWidth;
    var h = video.videoHeight;
    // 摄像头可能给出非正方形，原图绘制（注意 video 是 CSS 镜像，但数据本身不变）
    captureCanvas.width = w;
    captureCanvas.height = h;
    var ctx = captureCanvas.getContext('2d');
    // 镜像回正
    ctx.translate(w, 0);
    ctx.scale(-1, 1);
    ctx.drawImage(video, 0, 0, w, h);
    ctx.setTransform(1, 0, 0, 1, 0, 0);

    captureCanvas.toBlob(function (blob) {
      if (!blob) {
        showCameraStatus('拍照失败');
        return;
      }
      state.capturedBlob = blob;
      state.file = null;
      // 上传
      var file = new File([blob], 'capture-' + Date.now() + '.jpg', { type: 'image/jpeg' });
      uploadFile(file);
    }, 'image/jpeg', 0.92);
  });

  function startCamera() {
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      showCameraStatus('浏览器不支持摄像头');
      return;
    }
    showCameraStatus('正在请求摄像头权限...');
    var constraints = {
      video: { facingMode: 'user', width: { ideal: 1280 }, height: { ideal: 720 } },
      audio: false
    };
    navigator.mediaDevices.getUserMedia(constraints).then(function (s) {
      stream = s;
      video.srcObject = s;
      video.play();
      startCamBtn.textContent = '关闭摄像头';
      snapBtn.disabled = false;
      showCameraStatus('摄像头已就绪');
      // 亮度平衡开关默认开
      $('torchToggle').checked = true;
    }).catch(function (err) {
      showCameraStatus('无法访问摄像头: ' + err.message);
    });
  }

  function stopCamera() {
    if (stream) {
      stream.getTracks().forEach(function (t) { t.stop(); });
      stream = null;
      video.srcObject = null;
      startCamBtn.textContent = '开启摄像头';
      snapBtn.disabled = true;
      showCameraStatus('');
    }
  }

  function showCameraStatus(msg) { cameraStatus.textContent = msg; }

  // ---- 上传 ----
  function uploadFile(file) {
    hideError();
    showLoading(true);
    hideResult();

    var fd = new FormData();
    fd.append('image', file);

    fetch('/api/process', { method: 'POST', body: fd })
      .then(function (r) { return r.json(); })
      .then(function (data) {
        showLoading(false);
        if (data.success) showResult(data);
        else showError(data.message || '处理失败');
      })
      .catch(function (err) {
        showLoading(false);
        showError('网络错误: ' + err.message);
      });
  }

  // ---- 结果展示 ----
  function showResult(data) {
    $('origImg').src = data.original_url;
    $('cropImg').src = data.cropped_url;
    $('downloadLink').href = data.cropped_url;
    $('hasFace').textContent = data.has_face ? '是' : '否';
    $('faceInfo').textContent = data.has_face
      ? 'x=' + data.face_x + ', y=' + data.face_y + ', w=' + data.face_w + ', h=' + data.face_h
      : '未检测到';
    $('brightness').textContent = data.brightness.toFixed(1) + ' / 255';
    $('size').textContent = data.width + ' × ' + data.height;

    // 在原图上叠人脸框
    var faceBox = $('faceBox');
    faceBox.classList.remove('show');
    if (data.has_face) {
      var img = $('origImg');
      img.onload = function () {
        var naturalW = img.naturalWidth;
        var renderedW = img.clientWidth;
        var scale = renderedW / naturalW;
        faceBox.style.left = (data.face_x * scale) + 'px';
        faceBox.style.top = (data.face_y * scale) + 'px';
        faceBox.style.width = (data.face_w * scale) + 'px';
        faceBox.style.height = (data.face_h * scale) + 'px';
        faceBox.classList.add('show');
      };
    }
    $('result').classList.remove('hidden');
  }

  function hideResult() { $('result').classList.add('hidden'); }
  function showLoading(b) {
    if (b) $('loading').classList.remove('hidden');
    else $('loading').classList.add('hidden');
  }
  function showError(msg) {
    var e = $('error');
    e.textContent = msg;
    e.classList.remove('hidden');
  }
  function hideError() { $('error').classList.add('hidden'); }

  function formatSize(bytes) {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
    return (bytes / 1024 / 1024).toFixed(1) + ' MB';
  }
})();
