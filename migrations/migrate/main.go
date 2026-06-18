// migrations/migrate is called by Atlas CLI (atlas migrate diff --env local) to
// export the GORM schema as SQL. It is NOT a long-running service.
package main

import (
	"fmt"
	"os"

	"ariga.io/atlas-provider-gorm/gormschema"
	"temporal-wiki/shared/db"
)

func main() {
	stmts, err := gormschema.New("postgres").Load(
		&db.ScanRequest{},
		&db.ScanResult{},
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load gorm schema: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(stmts)
}
