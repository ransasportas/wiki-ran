# Atlas project configuration.
# Generate migrations:  atlas migrate diff --env local
# Apply migrations:     atlas migrate apply --env local

data "external_schema" "gorm" {
  program = [
    "go",
    "run",
    "./migrations/migrate",
  ]
}

env "local" {
  src = data.external_schema.gorm.url
  dev = "docker://postgres/16/dev?search_path=public"
  url = getenv("DATABASE_URL")
  migration {
    dir = "file://migrations"
  }
  format {
    migrate {
      diff = "{{ sql . \"  \" }}"
    }
  }
}


