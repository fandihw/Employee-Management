// Package swagger menyediakan spesifikasi OpenAPI 3.0 dan Swagger UI yang
// di-embed ke binary API. Route Swagger hanya didaftarkan untuk lingkungan
// pengembangan/test (bukan production).
package swagger

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/goccy/go-yaml"
)

//go:embed assets/openapi.yaml
var specYAML []byte

//go:embed assets/index.html
var indexHTML []byte

//go:embed assets/swagger-ui.css
var swaggerCSS []byte

//go:embed assets/swagger-ui-bundle.js
var swaggerBundleJS []byte

//go:embed assets/swagger-ui-standalone-preset.js
var swaggerPresetJS []byte

var (
	specOnce sync.Once
	specJSON []byte
	specErr  error
)

// SpecYAML mengembalikan isi spesifikasi OpenAPI YAML.
func SpecYAML() []byte {
	return specYAML
}

// SpecJSON mengembalikan spesifikasi OpenAPI dalam JSON. Konversi dilakukan
// sekali dari YAML embedded agar Swagger UI selalu mendapat dokumen yang sama.
func SpecJSON() ([]byte, error) {
	specOnce.Do(func() {
		var document any
		if err := yaml.Unmarshal(specYAML, &document); err != nil {
			specErr = err
			return
		}
		specJSON, specErr = json.Marshal(document)
	})
	return specJSON, specErr
}

// RegisterRoutes mendaftarkan Swagger UI dan spesifikasi OpenAPI di root router
// (di luar prefix /api/v1).
func RegisterRoutes(router *gin.Engine) {
	router.GET("/swagger", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/swagger/index.html")
	})
	router.GET("/swagger/", serveIndex)
	router.GET("/swagger/index.html", serveIndex)

	router.GET("/swagger/openapi.json", serveJSON)
	router.GET("/swagger/doc.json", serveJSON)
	router.GET("/swagger/openapi.yaml", serveYAML)

	router.GET("/swagger/swagger-ui.css", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=86400")
		c.Data(http.StatusOK, "text/css; charset=utf-8", swaggerCSS)
	})
	router.GET("/swagger/swagger-ui-bundle.js", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=86400")
		c.Data(http.StatusOK, "application/javascript; charset=utf-8", swaggerBundleJS)
	})
	router.GET("/swagger/swagger-ui-standalone-preset.js", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=86400")
		c.Data(http.StatusOK, "application/javascript; charset=utf-8", swaggerPresetJS)
	})
}

func serveIndex(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
}

func serveJSON(c *gin.Context) {
	payload, err := SpecJSON()
	if err != nil {
		c.Data(http.StatusInternalServerError, "application/json; charset=utf-8",
			[]byte(`{"error":{"code":"INTERNAL_SERVER_ERROR","message":"Gagal memuat spesifikasi OpenAPI."}}`))
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
}

func serveYAML(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", specYAML)
}
