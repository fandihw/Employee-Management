// Package migrations menyimpan file SQL migrasi dan meng-embed-nya ke binary.
package migrations

import "embed"

// FS berisi seluruh file *.sql di folder ini. File baru otomatis ikut
// terkompilasi setelah binary/command dijalankan ulang.
//
//go:embed *.sql
var FS embed.FS
