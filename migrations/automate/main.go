// migrations/automate runs GORM AutoMigrate to create / update the database schema.
// It is used by the Docker migrate service and the K8s pre-install Job.
// For generating Atlas SQL diff files, use migrations/migrate instead.
package main

import (
	"fmt"
	"os"

	"temporal-wiki/shared/config"
	"temporal-wiki/shared/db"
)

func main() {
	cfg := config.Load()
	database := db.Connect(cfg)

	if err := database.AutoMigrate(&db.ScanRequest{}, &db.ScanResult{}); err != nil {
		fmt.Fprintln(os.Stderr, "automigrate failed:", err)
		os.Exit(1)
	}
	fmt.Println("schema up to date")
}
