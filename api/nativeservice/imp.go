package nativeservice

import (
	"errors"
	"io"
	"net/http"

	"jarmaster-go/api/common"
	"jarmaster-go/api/pfmanage"
	"jarmaster-go/appservice/nativeservice"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

func Register(routes *gin.RouterGroup) {
	routes.POST("/list", withManager(func(c *gin.Context, m *nativeservice.Manager) (*resultutil.Result, error) {
		services, err := m.List()
		return resultutil.OkResult().Add("services", services), err
	}))
	routes.POST("/detail", withManager(func(c *gin.Context, m *nativeservice.Manager) (*resultutil.Result, error) {
		var input struct {
			ID string `json:"id"`
		}
		if err := bind(c, &input); err != nil {
			return nil, err
		}
		service, versions, err := m.Detail(input.ID)
		return resultutil.OkResult().Add("service", service).Add("versions", versions), err
	}))
	routes.POST("/save", withManager(func(c *gin.Context, m *nativeservice.Manager) (*resultutil.Result, error) {
		var input nativeservice.Edit
		if err := bind(c, &input); err != nil {
			return nil, err
		}
		id, err := m.Save(input)
		return resultutil.OkResult().Add("id", id), err
	}))
	routes.POST("/upload/:id", withManager(upload))
	routes.POST("/action", withManager(func(c *gin.Context, m *nativeservice.Manager) (*resultutil.Result, error) {
		var input struct {
			ID      string `json:"id"`
			Action  string `json:"action"`
			Version string `json:"version"`
		}
		if err := bind(c, &input); err != nil {
			return nil, err
		}
		op, err := m.Queue(input.ID, input.Action, input.Version)
		return resultutil.OkResult().Add("operationID", op), err
	}))
	routes.POST("/logs", withManager(func(c *gin.Context, m *nativeservice.Manager) (*resultutil.Result, error) {
		var input struct {
			ID string `json:"id"`
		}
		if err := bind(c, &input); err != nil {
			return nil, err
		}
		log, err := m.Logs(input.ID)
		return resultutil.OkResult().Add("log", log), err
	}))
	registerFileRoutes(routes.Group("/files"), func(id string) (string, error) {
		m, err := nativeservice.Default()
		if err != nil {
			return "", err
		}
		return m.ResolveDataDir(id)
	}, func(id, targetPath string) error {
		m, err := nativeservice.Default()
		if err != nil {
			return err
		}
		return m.SyncDataFileOwner(id, targetPath)
	})
}

func registerFileRoutes(
	files *gin.RouterGroup,
	resolveRoot func(id string) (string, error),
	syncOwner func(id, targetPath string) error,
) {
	files.POST("/list", func(c *gin.Context) {
		paramMap := resultutil.GetParamMap(c)
		id := common.GetString(paramMap, "id")
		if id == "" {
			resultutil.ErrorResultWithMsg("参数 id 不能为空").WriteJSON(c)
			return
		}
		rootDir, err := resolveRoot(id)
		if err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}
		pfmanage.HandleListRoot(c, rootDir, common.GetString(paramMap, "prefix"), common.GetString(paramMap, "search"))
	})

	files.POST("/detail", func(c *gin.Context) {
		paramMap := resultutil.GetParamMap(c)
		id := common.GetString(paramMap, "id")
		fileName := common.GetString(paramMap, "fileName")
		if id == "" {
			resultutil.ErrorResultWithMsg("参数 id 不能为空").WriteJSON(c)
			return
		}
		if fileName == "" {
			resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
			return
		}
		rootDir, err := resolveRoot(id)
		if err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}
		pfmanage.HandleDetailRoot(c, rootDir, common.GetString(paramMap, "prefix"), fileName)
	})

	files.GET("/download", func(c *gin.Context) {
		id := c.Query("id")
		fileName := c.Query("fileName")
		if id == "" {
			c.String(http.StatusBadRequest, "参数 id 不能为空")
			return
		}
		if fileName == "" {
			c.String(http.StatusBadRequest, "参数 fileName 不能为空")
			return
		}
		rootDir, err := resolveRoot(id)
		if err != nil {
			c.String(http.StatusNotFound, err.Error())
			return
		}
		pfmanage.HandleDownloadRoot(c, rootDir, c.Query("prefix"), fileName)
	})

	files.POST("/upload", func(c *gin.Context) {
		id := c.PostForm("id")
		if id == "" {
			resultutil.ErrorResultWithMsg("参数 id 不能为空").WriteJSON(c)
			return
		}
		rootDir, err := resolveRoot(id)
		if err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}
		var postSave func(string) error
		if syncOwner != nil {
			postSave = func(targetPath string) error {
				return syncOwner(id, targetPath)
			}
		}
		pfmanage.HandleUploadRoot(c, rootDir, c.PostForm("prefix"), postSave)
	})

	files.POST("/delete", func(c *gin.Context) {
		paramMap := resultutil.GetParamMap(c)
		id := common.GetString(paramMap, "id")
		fileName := common.GetString(paramMap, "fileName")
		if id == "" || fileName == "" {
			resultutil.ErrorResultWithMsg("参数不完整").WriteJSON(c)
			return
		}
		rootDir, err := resolveRoot(id)
		if err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}
		pfmanage.HandleDeleteRoot(c, rootDir, common.GetString(paramMap, "prefix"), fileName)
	})
}

func withManager(handler func(*gin.Context, *nativeservice.Manager) (*resultutil.Result, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		m, err := nativeservice.Default()
		if err == nil {
			var result *resultutil.Result
			result, err = handler(c, m)
			if err == nil {
				result.WriteJSON(c)
				return
			}
		}
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
	}
}

func bind(c *gin.Context, dst any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	if err := c.ShouldBindJSON(dst); err != nil {
		return errors.New("无效的服务部署请求")
	}
	return nil
}

func upload(c *gin.Context, m *nativeservice.Manager) (*resultutil.Result, error) {
	id := c.Param("id")
	if !nativeservice.ValidID(id) {
		return nil, errors.New("服务 ID 无效")
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, nativeservice.MaxUpload+(64<<10))
	reader, err := c.Request.MultipartReader()
	if err != nil {
		return nil, errors.New("请选择要上传的二进制文件")
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		return nil, errors.New("只接受一个二进制文件")
	}
	// Validate the multipart terminator before the manager publishes the file.
	version, err := m.Upload(id, part.FileName(), &singleFile{file: part, next: func() error {
		if _, err := reader.NextPart(); err != io.EOF {
			return errors.New("上传未完整结束，或包含多个文件")
		}
		return nil
	}})
	return resultutil.OkResult().Add("version", version), err
}

type singleFile struct {
	file io.Reader
	next func() error
}

func (f *singleFile) Read(p []byte) (int, error) {
	n, err := f.file.Read(p)
	if err == io.EOF {
		if tail := f.next(); tail != nil {
			return n, tail
		}
	} else if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return n, errors.New("上传文件超过 256 MiB")
		}
	}
	return n, err
}
