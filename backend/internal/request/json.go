// Package request menyediakan helper pembacaan request HTTP.
package request

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// DecodeJSON membaca tepat satu objek JSON dari body request ke dst.
// Body dibatasi 1 MiB dan field yang tidak dikenal ditolak agar typo pada
// nama field tidak diam-diam diabaikan.
func DecodeJSON(c *gin.Context, dst any) error {
	if c.Request.Body == nil {
		return errors.New("body request kosong")
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONBodyBytes)

	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("decode body JSON: %w", err)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("body harus berisi tepat satu objek JSON")
	}
	return nil
}
