package frontend

import (
	"embed"
	"fmt"
	"github.com/gin-gonic/gin"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Include Vite chunks whose generated names begin with an underscore.
//
//go:embed all:dist
var staticFiles embed.FS

func InitFrontend(router *gin.Engine, relativePath string) {
	router.GET(relativePath, func(c *gin.Context) {
		indexHTML, err := staticFiles.ReadFile("dist/index.html")
		if err != nil {
			c.String(http.StatusInternalServerError, "Internal Server Error")
			return
		}
		c.Data(http.StatusOK, "text/html", []byte(replaceRelativePaths(string(indexHTML), relativePath)))
	})

	iconPath := path.Join(relativePath, "favicon.svg")
	router.GET(iconPath, func(c *gin.Context) {
		icon, err := staticFiles.ReadFile("dist/favicon.svg")
		if err != nil {
			c.String(http.StatusInternalServerError, "Internal Server Error")
			return
		}
		c.Data(http.StatusOK, "image/svg+xml", icon)
	})
	router.GET(path.Join(relativePath, "favicon.ico"), func(c *gin.Context) {
		c.Redirect(http.StatusTemporaryRedirect, iconPath)
	})

	router.StaticFS(path.Join(relativePath, "assets"), http.FS(getStaticFS()))

	router.NoRoute(func(c *gin.Context) {
		filePath := c.Request.URL.Path
		if relativePath != "/" && !strings.HasPrefix(filePath, relativePath) {
			c.String(http.StatusNotFound, "404")
			return
		}
		fileContent, err := getFileContent(filePath)
		if err != nil {
			c.String(http.StatusNotFound, "404")
			return
		}
		c.Data(http.StatusOK, http.DetectContentType(fileContent), fileContent)
	})
}

func getStaticFS() fs.FS {
	staticFs, _ := fs.Sub(staticFiles, "dist/assets")
	return staticFs
}

func getFileContent(filePath string) ([]byte, error) {
	fileContent, err := staticFiles.ReadFile(fmt.Sprintf("dist%s", filePath))
	if err != nil {
		return nil, err
	}
	return fileContent, nil
}

func replaceRelativePaths(htmlContent string, basePath string) string {
	if basePath == "/" {
		basePath = ""
	}
	htmlContent = strings.ReplaceAll(htmlContent, "/__dynamic_base__/", basePath+"/")
	injection := fmt.Sprintf(`
	<script>
		window.__dynamic_base__ = "%s";
	</script>`, basePath)
	return strings.Replace(htmlContent, "</head>", injection+"</head>", 1)
}
