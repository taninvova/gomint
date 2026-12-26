// gomint - interactive scaffolder for Go web services.
//
// Usage:
//
//	gomint new <project-name> [flags]
//
// Always included: godotenv + typed/validated config (.env), zerolog, air
// (.air.toml), justfile, Dockerfile, env-based feature flags, and a
// docker-compose.yml for the local services. Prompted: web framework,
// database (SQL or MongoDB), ORM / data layer, and the RabbitMQ (CloudAMQP),
// Redis and OpenSearch clients. Every prompt can be pre-answered by a flag,
// and -y accepts the defaults for anything not given.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
)

type option struct{ key, label string }

var (
	frameworks = []option{
		{"nethttp", "net/http (standard library)"},
		{"chi", "chi"},
		{"gin", "Gin"},
		{"echo", "Echo v4"},
		{"echo5", "Echo v5"},
		{"fiber", "Fiber"},
	}
	databases = []option{
		{"postgres", "PostgreSQL (pgx)"},
		{"mysql", "MySQL (go-sql-driver)"},
		{"sqlite", "SQLite (pure Go, no cgo)"},
		{"mongodb", "MongoDB (official driver)"},
		{"none", "No database"},
	}
	orms = []option{
		{"sql", "database/sql only (no ORM)"},
		{"sqlx", "sqlx"},
		{"gorm", "GORM"},
		{"bun", "Bun"},
		{"ent", "ent (schema + code generation)"},
	}
)

type project struct {
	Name, Module, Dir  string
	Framework, DB, ORM string
	RabbitMQ           bool
	Redis              bool
	OpenSearch         bool
	Migrations         bool   // goose SQL migrations, or Atlas with ent
	GoVersion          string // e.g. "1.25", used for the Docker image tag
}

var in = bufio.NewReader(os.Stdin)

// sqlDB reports whether the project uses a SQL database, which is what the
// data layers and goose migrations apply to.
func (p project) sqlDB() bool { return p.DB != "none" && p.DB != "mongodb" }

// goose and atlas report which migration tool the project uses. ent projects
// get Atlas, which writes each migration by comparing ent/schema with the
// migrations already in the folder.
func (p project) goose() bool { return p.Migrations && p.ORM != "ent" }
func (p project) atlas() bool { return p.Migrations && p.ORM == "ent" }

// version is set by the release build: go build -ldflags "-X main.version=v1.2.3".
var version = "dev"

// buildVersion returns the release version, or for a "go install ...@v1.2.3"
// build the module version recorded by the Go toolchain.
func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

func main() {
	var (
		fModule    = flag.String("module", "", "Go module path (default: project name)")
		fFramework = flag.String("framework", "", "web framework: "+keys(frameworks))
		fDB        = flag.String("db", "", "database: "+keys(databases))
		fORM       = flag.String("orm", "", "data layer: "+keys(orms))
		fRabbit    = flag.String("rabbitmq", "", "include RabbitMQ / CloudAMQP client: yes|no")
		fRedis     = flag.String("redis", "", "include Redis client: yes|no")
		fSearch    = flag.String("opensearch", "", "include OpenSearch client: yes|no")
		fMigrate   = flag.String("migrations", "", "add SQL migrations: yes|no (goose, or Atlas with -orm ent; SQL databases only)")
		fYes       = flag.Bool("y", false, "accept defaults for everything not set by a flag")
		fNoTidy    = flag.Bool("no-tidy", false, "skip 'go mod tidy' (no network needed)")
		fNoGit     = flag.Bool("no-git", false, "skip 'git init'")
	)
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gomint new <project-name> [flags]\n       gomint version")
		flag.PrintDefaults()
	}
	if len(os.Args) > 1 && strings.TrimLeft(os.Args[1], "-") == "version" {
		fmt.Println("gomint", buildVersion())
		return
	}
	if len(os.Args) < 2 || os.Args[1] != "new" {
		flag.Usage()
		os.Exit(2)
	}
	// Accept the name before or after the flags.
	args, name := os.Args[2:], ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name, args = args[0], args[1:]
	}
	flag.CommandLine.Parse(args)
	if name == "" {
		name = flag.Arg(0)
	}

	if _, err := exec.LookPath("go"); err != nil {
		fatal("the go toolchain was not found on PATH")
	}

	p := project{Name: name}
	if p.Name == "" {
		if *fYes {
			flag.Usage()
			os.Exit(2)
		}
		p.Name = ask("Project name", "myapp")
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`).MatchString(p.Name) {
		fatal("project name %q: use letters, digits, '.', '_' and '-' only", p.Name)
	}
	p.Dir = p.Name
	if _, err := os.Stat(p.Dir); err == nil {
		fatal("%q already exists - pick another name or remove it", p.Dir)
	}

	p.Module = *fModule
	if p.Module == "" {
		p.Module = p.Name
		if !*fYes {
			p.Module = ask("Go module path (e.g. github.com/you/"+p.Name+")", p.Name)
		}
	}
	p.Framework = pick("Web framework", frameworks, *fFramework, *fYes)
	p.DB = pick("Database", databases, *fDB, *fYes)
	p.ORM = "sql"
	if p.sqlDB() {
		p.ORM = pick("ORM / data layer", orms, *fORM, *fYes)
	}
	p.RabbitMQ = yesNo("rabbitmq", *fRabbit, "Include RabbitMQ client (CloudAMQP)?", true, *fYes)
	p.Redis = yesNo("redis", *fRedis, "Include Redis client?", false, *fYes)
	p.OpenSearch = yesNo("opensearch", *fSearch, "Include OpenSearch client?", false, *fYes)
	if p.sqlDB() {
		label := "Add SQL migrations (goose)?"
		if p.ORM == "ent" {
			label = "Add migrations generated from the ent schema (Atlas)?"
		}
		p.Migrations = yesNo("migrations", *fMigrate, label, true, *fYes)
	}
	p.GoVersion = goMinorVersion()

	files := p.files()
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		full := filepath.Join(p.Dir, filepath.FromSlash(path))
		must(os.MkdirAll(filepath.Dir(full), 0o755))
		must(os.WriteFile(full, []byte(files[path]), 0o644))
		fmt.Println("  create", filepath.ToSlash(filepath.Join(p.Dir, path)))
	}

	must(run(p.Dir, "go", "mod", "init", p.Module))
	run(p.Dir, "gofmt", "-w", ".")
	tidied := false
	generated := p.ORM != "ent"
	if p.ORM == "ent" && !*fNoTidy {
		fmt.Println("  generating ent client (downloads entgo.io/ent)...")
		if err := run(p.Dir, "go", "run", "-mod=mod", "entgo.io/ent/cmd/ent", "generate", "./ent/schema"); err != nil {
			fmt.Println("  ! ent code generation failed - run 'just generate' once you are online")
		} else {
			generated = true
		}
	}
	if generated && !*fNoTidy {
		fmt.Println("  go mod tidy (downloading dependencies)...")
		if err := run(p.Dir, "go", "mod", "tidy"); err != nil {
			fmt.Println("  ! go mod tidy failed - run it yourself once you are online")
		} else {
			tidied = true
		}
	}
	if !*fNoGit {
		if _, err := exec.LookPath("git"); err == nil {
			run(p.Dir, "git", "init", "-q")
		}
	}

	fmt.Printf("\nDone. %s is ready:\n\n  cd %s\n", p.Name, p.Dir)
	if !generated {
		fmt.Println("  just generate   # builds the ent client from ent/schema")
	}
	if !tidied {
		fmt.Println("  go mod tidy")
	}
	fmt.Println("  just setup     # installs air" + map[bool]string{true: " and goose"}[p.goose()])
	if p.compose() != "" {
		fmt.Println("  just up        # starts local services from docker-compose.yml")
	}
	if p.atlas() {
		fmt.Println("  just migrate-new init   # writes the first migration from ent/schema (needs the Atlas CLI)")
	}
	if p.Migrations {
		fmt.Println("  just migrate   # applies migrations/")
	}
	fmt.Println("  just dev       # live reload on http://localhost:8080/healthz")
	if p.atlas() {
		fmt.Println("\nMigrations use the Atlas CLI: brew install ariga/tap/atlas, or see https://atlasgo.io/docs")
	}
	if p.DB == "mongodb" {
		fmt.Println("\nNo migration tool is set up for MongoDB. README.md shows how to add golang-migrate if you want one.")
	}
	if p.RabbitMQ {
		fmt.Println("\n.env points RabbitMQ at the local container; put your CloudAMQP URL in CLOUDAMQP_URL to use the hosted broker.")
	}
}

// ---------- prompts ----------

func ask(label, def string) string {
	fmt.Printf("%s [%s]: ", label, def)
	line, _ := in.ReadString('\n')
	if line = strings.TrimSpace(line); line == "" {
		return def
	}
	return line
}

func confirm(label string, def bool) bool {
	d := "Y/n"
	if !def {
		d = "y/N"
	}
	for {
		switch strings.ToLower(ask(label, d)) {
		case "y", "yes":
			return true
		case "n", "no":
			return false
		case strings.ToLower(d):
			return def
		}
	}
}

// yesNo resolves a yes/no choice: from the flag if given, the default when -y
// is set, otherwise by asking.
func yesNo(flagName, preset, label string, def, yes bool) bool {
	switch strings.ToLower(preset) {
	case "yes", "y", "true":
		return true
	case "no", "n", "false":
		return false
	case "":
		if yes {
			return def
		}
		return confirm(label, def)
	}
	fatal("-%s must be yes or no", flagName)
	return false
}

// pick resolves one choice: from the flag if given, the first option when
// -y is set, otherwise by asking. Answers may be a number or a key.
func pick(label string, opts []option, preset string, yes bool) string {
	find := func(s string) (string, bool) {
		s = strings.ToLower(strings.TrimSpace(s))
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(opts) {
			return opts[n-1].key, true
		}
		for _, o := range opts {
			if o.key == s {
				return o.key, true
			}
		}
		return "", false
	}
	if preset != "" {
		k, ok := find(preset)
		if !ok {
			fatal("%s: unknown value %q (choose from %s)", label, preset, keys(opts))
		}
		return k
	}
	if yes {
		return opts[0].key
	}
	fmt.Printf("\n%s:\n", label)
	for i, o := range opts {
		fmt.Printf("  %d) %s\n", i+1, o.label)
	}
	for {
		if k, ok := find(ask("Choose", "1")); ok {
			return k
		}
		fmt.Println("  please enter a number from the list")
	}
}

func keys(opts []option) string {
	ks := make([]string, len(opts))
	for i, o := range opts {
		ks[i] = o.key
	}
	return strings.Join(ks, "|")
}

// ---------- helpers ----------

func run(dir, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %s:\n%s\n", name, strings.Join(args, " "), out)
	}
	return err
}

func goMinorVersion() string {
	out, err := exec.Command("go", "env", "GOVERSION").Output()
	if m := regexp.MustCompile(`go(\d+\.\d+)`).FindSubmatch(out); err == nil && m != nil {
		return string(m[1])
	}
	return "1"
}

func must(err error) {
	if err != nil {
		fatal("%v", err)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}

// ---------- file generation ----------

func (p project) fill(s string) string {
	return strings.NewReplacer(
		"__APP__", p.Name,
		"__MODULE__", p.Module,
		"__GOVERSION__", p.GoVersion,
	).Replace(strings.TrimLeft(s, "\n"))
}

func (p project) files() map[string]string {
	f := map[string]string{
		"cmd/" + p.Name + "/main.go": p.mainGo(),
		"internal/config/config.go":  p.configGo(),
		"internal/logger/logger.go":  tplLogger,
		"internal/server/server.go":  servers[p.Framework],
		".env.example":               p.envFile(),
		".env":                       p.envFile(),
		".gitignore":                 tplGitignore,
		".dockerignore":              tplDockerignore,
		".air.toml":                  tplAir,
		"justfile":                   tplJustfile,
		"Dockerfile":                 tplDockerfile,
		"README.md":                  p.readme(),
	}
	if p.DB != "none" {
		f["internal/database/database.go"] = p.databaseGo()
	}
	if p.RabbitMQ {
		f["internal/queue/rabbitmq.go"] = tplQueue
	}
	if p.Redis {
		f["internal/cache/redis.go"] = tplCache
	}
	if p.OpenSearch {
		f["internal/search/opensearch.go"] = tplSearch
	}
	if c := p.compose(); c != "" {
		f["docker-compose.yml"] = c
		f["justfile"] += tplJustCompose
	}
	if p.atlas() {
		f["justfile"] = strings.Replace(f["justfile"], "    go mod download\n",
			"    go mod download\n    @command -v atlas >/dev/null || echo \"Migrations need the Atlas CLI: brew install ariga/tap/atlas, or see https://atlasgo.io/docs\"\n", 1)
		f["justfile"] += strings.ReplaceAll(tplJustAtlas, "__ATLAS_DEV__", atlasURLs[p.DB].dev)
	}
	if p.goose() {
		m := migrations[p.DB]
		f["migrations/00001_init.sql"] = m.sql
		f["justfile"] = strings.Replace(f["justfile"], "    go mod download\n",
			"    go mod download\n    go install github.com/pressly/goose/v3/cmd/goose@latest\n", 1)
		f["justfile"] += strings.ReplaceAll(tplJustMigrate, "__GOOSE__", m.driver)
	}
	if p.ORM == "ent" {
		f["ent/generate.go"] = tplEntGenerate
		f["ent/schema/user.go"] = tplEntSchema
		f["justfile"] += tplJustGenerate
	}
	for path, body := range f {
		f[path] = p.fill(body)
	}
	return f
}

func (p project) mainGo() string {
	imports := []string{"config", "logger", "server"}
	var dbBlock, mqBlock, cacheBlock, searchBlock string
	if p.DB != "none" {
		imports = append(imports, "database")
		dbBlock = `
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("connect database")
	}
	defer database.Close(db)
	log.Info().Msg("database connected")
`
	}
	if p.RabbitMQ {
		imports = append(imports, "queue")
		mqBlock = `
	if cfg.CloudAMQPURL == "" {
		log.Warn().Msg("CLOUDAMQP_URL not set - RabbitMQ disabled")
	} else {
		mq, err := queue.Connect(context.Background(), cfg.CloudAMQPURL)
		if err != nil {
			log.Fatal().Err(err).Msg("connect rabbitmq")
		}
		defer mq.Close()
		log.Info().Msg("rabbitmq connected")
	}
`
	}
	if p.Redis {
		imports = append(imports, "cache")
		cacheBlock = `
	if cfg.RedisURL == "" {
		log.Warn().Msg("REDIS_URL not set - Redis disabled")
	} else {
		rdb, err := cache.Connect(context.Background(), cfg.RedisURL)
		if err != nil {
			log.Fatal().Err(err).Msg("connect redis")
		}
		defer rdb.Close()
		log.Info().Msg("redis connected")
	}
`
	}
	if p.OpenSearch {
		imports = append(imports, "search")
		searchBlock = `
	if cfg.OpenSearchURL == "" {
		log.Warn().Msg("OPENSEARCH_URL not set - OpenSearch disabled")
	} else {
		osc, err := search.Connect(context.Background(), cfg.OpenSearchURL)
		if err != nil {
			log.Fatal().Err(err).Msg("connect opensearch")
		}
		defer osc.Close()
		log.Info().Msg("opensearch connected")
	}
`
	}
	sort.Strings(imports)
	var imp strings.Builder
	for _, i := range imports {
		imp.WriteString("\t\"__MODULE__/internal/" + i + "\"\n")
	}
	return `
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

` + imp.String() + `)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	log := logger.New(cfg.LogLevel, cfg.AppEnv)
` + dbBlock + mqBlock + cacheBlock + searchBlock + `
	srv := server.New(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Info().Str("port", cfg.Port).Msg("server starting")
		if err := srv.Start(":" + cfg.Port); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("server failed")
			stop()
		}
	}()

	<-ctx.Done()
	log.Info().Msg("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("graceful shutdown failed")
	}
}
`
}

func (p project) envFile() string {
	s := "APP_ENV=development\nPORT=8080\nLOG_LEVEL=debug\n"
	switch p.DB {
	case "postgres":
		s += "\nDATABASE_URL=postgres://postgres:postgres@localhost:5432/__APP__?sslmode=disable\n"
	case "mysql":
		s += "\nDATABASE_URL=root:root@tcp(localhost:3306)/__APP__?parseTime=true\n"
	case "sqlite":
		if p.ORM == "ent" { // ent migrations require foreign keys on
			s += "\nDATABASE_URL=file:__APP__.db?_pragma=foreign_keys(1)\n"
		} else {
			s += "\nDATABASE_URL=file:__APP__.db\n"
		}
	case "mongodb":
		// 127.0.0.1, not localhost: mongod listens on IPv4 only, and localhost
		// can resolve to ::1, which some Docker runtimes forward over IPv6.
		s += "\n# The path names the database the app uses.\nDATABASE_URL=mongodb://127.0.0.1:27017/__APP__\n"
	}
	if p.atlas() {
		s += "\n# The same database in the URL form the Atlas CLI takes (just migrate).\nATLAS_URL=" + atlasURLs[p.DB].url + "\n"
	}
	s += "\n# Feature flags: one bool per flag in internal/config (Features struct)\nFEATURE_EXAMPLE=false\n"
	if p.RabbitMQ {
		s += "\n# Local broker from docker-compose.yml. For the hosted one, paste the URL from the\n# CloudAMQP console (amqps://user:pass@host/vhost). Empty disables RabbitMQ.\nCLOUDAMQP_URL=amqp://guest:guest@localhost:5672\n"
	}
	if p.Redis {
		s += "\n# Local Redis from docker-compose.yml. Use rediss:// for TLS. Empty disables Redis.\nREDIS_URL=redis://localhost:6379/0\n"
	}
	if p.OpenSearch {
		s += "\n# Local OpenSearch from docker-compose.yml. A hosted cluster takes\n# https://user:pass@host:9200. Empty disables OpenSearch.\nOPENSEARCH_URL=http://localhost:9200\n"
	}
	return s
}

// databaseGo builds internal/database for the chosen driver + data layer.
func (p project) databaseGo() string {
	if p.DB == "mongodb" {
		return tplMongo
	}
	type drv struct{ name, pkg, gormPkg, gormAlias, bunDialect, entDialect string }
	d := map[string]drv{
		"postgres": {"pgx", "github.com/jackc/pgx/v5/stdlib", "gorm.io/driver/postgres", "postgres", "pgdialect", "Postgres"},
		"mysql":    {"mysql", "github.com/go-sql-driver/mysql", "gorm.io/driver/mysql", "mysql", "mysqldialect", "MySQL"},
		"sqlite":   {"sqlite", "modernc.org/sqlite", "github.com/glebarez/sqlite", "sqlite", "sqlitedialect", "SQLite"},
	}[p.DB]

	const pool = `
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
`
	switch p.ORM {
	case "ent":
		return `
// Package database opens the application's database connection.
package database

import (
	"database/sql"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "` + d.pkg + `"

	"__MODULE__/ent"
)

// Open connects, pings and returns the generated ent client.
// Schemas live in ent/schema; run "just generate" after changing them.
// Tables come from the migrations (just migrate-new, just migrate). In a
// project without them, create tables with client.Schema.Create(ctx).
func Open(url string) (*ent.Client, error) {
	db, err := sql.Open("` + d.name + `", url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
` + pool + `
	return ent.NewClient(ent.Driver(entsql.OpenDB(dialect.` + d.entDialect + `, db))), nil
}

func Close(c *ent.Client) { _ = c.Close() }
`
	case "sqlx":
		return `
// Package database opens the application's database connection.
package database

import (
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	_ "` + d.pkg + `"
)

// Open connects and pings the database.
func Open(url string) (*sqlx.DB, error) {
	db, err := sqlx.Connect("` + d.name + `", url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
` + pool + `
	return db, nil
}

func Close(db *sqlx.DB) { _ = db.Close() }
`
	case "gorm":
		return `
// Package database opens the application's database connection.
package database

import (
	"fmt"
	"time"

	"` + d.gormPkg + `"
	"gorm.io/gorm"
)

// Open connects and pings the database.
func Open(url string) (*gorm.DB, error) {
	gdb, err := gorm.Open(` + d.gormAlias + `.Open(url), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db, err := gdb.DB()
	if err != nil {
		return nil, err
	}
` + pool + `
	return gdb, nil
}

func Close(gdb *gorm.DB) {
	if db, err := gdb.DB(); err == nil {
		_ = db.Close()
	}
}
`
	case "bun":
		return `
// Package database opens the application's database connection.
package database

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/` + d.bunDialect + `"
	_ "` + d.pkg + `"
)

// Open connects and pings the database.
func Open(url string) (*bun.DB, error) {
	db, err := sql.Open("` + d.name + `", url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
` + pool + `
	return bun.NewDB(db, ` + d.bunDialect + `.New()), nil
}

func Close(db *bun.DB) { _ = db.Close() }
`
	default:
		return `
// Package database opens the application's database connection.
package database

import (
	"database/sql"
	"fmt"
	"time"

	_ "` + d.pkg + `"
)

// Open connects and pings the database.
func Open(url string) (*sql.DB, error) {
	db, err := sql.Open("` + d.name + `", url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
` + pool + `
	return db, nil
}

func Close(db *sql.DB) { _ = db.Close() }
`
	}
}

func (p project) readme() string {
	label := func(opts []option, key string) string {
		for _, o := range opts {
			if o.key == key {
				return o.label
			}
		}
		return key
	}
	s := "# __APP__\n\n" +
		"- Web: " + label(frameworks, p.Framework) + "\n" +
		"- Database: " + label(databases, p.DB) + "\n"
	if p.sqlDB() {
		s += "- Data layer: " + label(orms, p.ORM) + "\n"
	}
	if p.RabbitMQ {
		s += "- Messaging: RabbitMQ via CloudAMQP (cloudamqp/amqp-client.go)\n"
	}
	if p.Redis {
		s += "- Cache: Redis (redis/go-redis)\n"
	}
	if p.OpenSearch {
		s += "- Search: OpenSearch (opensearch-project/opensearch-go)\n"
	}
	if p.goose() {
		s += "- Migrations: goose (migrations/)\n"
	}
	if p.atlas() {
		s += "- Migrations: Atlas, generated from ent/schema (migrations/)\n"
	}
	run := "    just setup   # one-time: install tools, download modules\n"
	if p.compose() != "" {
		run += "    just up      # start local services (docker compose)\n"
	}
	if p.atlas() {
		run += "    just migrate-new init # first time: write a migration from ent/schema\n"
	}
	if p.Migrations {
		run += "    just migrate # apply migrations\n"
	}
	extra := ""
	if p.atlas() {
		extra = readmeAtlas
	}
	if p.DB == "mongodb" {
		extra = strings.ReplaceAll(readmeMongoMigrations, "§", "`")
	}
	return s + `- Config: .env via godotenv, parsed and validated by caarlos0/env
- Logging: zerolog
- Feature flags: FEATURE_* variables (internal/config Features struct)

## Run

` + run + `    just dev     # live reload
    just         # list every recipe

Health check: http://localhost:8080/healthz

## Layout

    cmd/__APP__/        entry point
    internal/config/    environment / .env loading
    internal/logger/    zerolog setup
    internal/server/    HTTP server and routes
    internal/database/  database connection (if selected)
    internal/queue/     RabbitMQ client (if selected)
    internal/cache/     Redis client (if selected)
    internal/search/    OpenSearch client (if selected)
    ent/schema/         ent schemas (if selected); "just generate" rebuilds ent/
    migrations/         SQL migrations (if selected)
` + extra
}

const readmeAtlas = `
## Migrations

Migrations are SQL files in migrations/, written by the
[Atlas CLI](https://atlasgo.io/docs) from the ent schema. Install it with
"brew install ariga/tap/atlas" or "curl -sSf https://atlasgo.sh | sh".

    # edit ent/schema, then:
    just generate
    just migrate-new add_orders   # compares ent/schema with migrations/ and writes the difference
    just migrate                  # applies pending migrations to ATLAS_URL

Review each generated file before applying it. "just migrate-new" needs a
scratch database to work out the difference; the justfile gives Atlas a
"--dev-url" for that, which for Postgres and MySQL starts a throwaway Docker
container. ATLAS_URL in .env is the same database as DATABASE_URL, in the URL
form Atlas takes.
`

// Uses § for backticks, like configGo.
const readmeMongoMigrations = `
## Migrations

MongoDB has no schema to migrate, so no migration tool is set up. If you want
versioned changes for indexes, validators or data fixes,
[golang-migrate](https://github.com/golang-migrate/migrate) is the tool to
use: it supports MongoDB and takes the same DATABASE_URL.

    go install -tags 'mongodb' github.com/golang-migrate/migrate/v4/cmd/migrate@latest

    migrate create -ext json -dir migrations -seq add_users_email_index
    migrate -path migrations -database "$DATABASE_URL" up
    migrate -path migrations -database "$DATABASE_URL" down 1

Each migration is a pair of JSON files holding a list of database commands.
§000001_add_users_email_index.up.json§:

    [
      {
        "createIndexes": "users",
        "indexes": [{ "key": { "email": 1 }, "name": "users_email_unique", "unique": true }]
      }
    ]

§000001_add_users_email_index.down.json§:

    [
      { "dropIndexes": "users", "index": "users_email_unique" }
    ]
`

// configGo builds internal/config. Struct tags need backticks, which cannot
// sit inside a raw string, so the template uses § and swaps it afterwards.
func (p project) configGo() string {
	fields := ""
	if p.DB != "none" {
		fields += "\tDatabaseURL string §env:\"DATABASE_URL,required,notEmpty\"§\n"
	}
	if p.RabbitMQ {
		fields += "\t// Empty disables RabbitMQ.\n\tCloudAMQPURL string §env:\"CLOUDAMQP_URL\"§\n"
	}
	if p.Redis {
		fields += "\t// Empty disables Redis.\n\tRedisURL string §env:\"REDIS_URL\"§\n"
	}
	if p.OpenSearch {
		fields += "\t// Empty disables OpenSearch.\n\tOpenSearchURL string §env:\"OPENSEARCH_URL\"§\n"
	}
	return strings.ReplaceAll(strings.Replace(tplConfig, "__FIELDS__", fields, 1), "§", "`")
}

// compose returns docker-compose.yml for the local dependencies, or "" if
// the project needs none (SQLite / no database, and no RabbitMQ, Redis or
// OpenSearch).
func (p project) compose() string {
	var services, volumes string
	switch p.DB {
	case "postgres":
		services += composePostgres
		volumes += "  pgdata:\n"
	case "mysql":
		services += composeMySQL
		volumes += "  mysqldata:\n"
	case "mongodb":
		services += composeMongo
		volumes += "  mongodata:\n"
	}
	if p.RabbitMQ {
		services += composeRabbit
	}
	if p.Redis {
		services += composeRedis
	}
	if p.OpenSearch {
		services += composeOpenSearch
		volumes += "  osdata:\n"
	}
	if services == "" {
		return ""
	}
	out := "# Local development dependencies. Start with: just up\nservices:\n" + services
	if volumes != "" {
		out += "\nvolumes:\n" + volumes
	}
	return out
}

const composePostgres = `  postgres:
    image: postgres:17-alpine
    environment:
      POSTGRES_PASSWORD: postgres
      POSTGRES_DB: __APP__
    ports: ["5432:5432"]
    volumes: ["pgdata:/var/lib/postgresql/data"]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres"]
      interval: 2s
      timeout: 3s
      retries: 30
`

const composeMySQL = `  mysql:
    image: mysql:8.4
    environment:
      MYSQL_ROOT_PASSWORD: root
      MYSQL_DATABASE: __APP__
    ports: ["3306:3306"]
    volumes: ["mysqldata:/var/lib/mysql"]
    healthcheck:
      test: ["CMD", "mysqladmin", "ping", "-h", "127.0.0.1", "-proot"]
      interval: 2s
      timeout: 3s
      retries: 30
`

const composeRabbit = `  rabbitmq:
    image: rabbitmq:4-management-alpine
    ports: ["5672:5672", "15672:15672"] # 15672 = management UI (guest / guest)
    healthcheck:
      test: ["CMD", "rabbitmq-diagnostics", "-q", "ping"]
      interval: 3s
      timeout: 5s
      retries: 30
`

const composeMongo = `  mongo:
    image: mongo:8
    ports: ["27017:27017"]
    volumes: ["mongodata:/data/db"]
    healthcheck:
      test: ["CMD", "mongosh", "--quiet", "--eval", "db.adminCommand('ping').ok"]
      interval: 3s
      timeout: 5s
      retries: 30
`

const composeRedis = `  redis:
    image: redis:8-alpine
    ports: ["6379:6379"]
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 2s
      timeout: 3s
      retries: 30
`

// Security is off so local development works over plain HTTP with no
// certificates or password. Never run it this way outside your machine.
const composeOpenSearch = `  opensearch:
    image: opensearchproject/opensearch:3
    environment:
      discovery.type: single-node
      DISABLE_SECURITY_PLUGIN: "true"
      DISABLE_INSTALL_DEMO_CONFIG: "true"
      OPENSEARCH_JAVA_OPTS: "-Xms512m -Xmx512m"
    ports: ["9200:9200"]
    volumes: ["osdata:/usr/share/opensearch/data"]
    healthcheck:
      test: ["CMD-SHELL", "curl -fs http://localhost:9200/_cluster/health >/dev/null"]
      interval: 5s
      timeout: 5s
      retries: 30
`

const tplJustCompose = `
# start local services from docker-compose.yml and wait until healthy
up:
    docker compose up -d --wait

# stop local services
down:
    docker compose down
`

const tplJustMigrate = `
# apply pending migrations
migrate:
    goose -dir migrations __GOOSE__ "$DATABASE_URL" up

# roll back the last migration
migrate-down:
    goose -dir migrations __GOOSE__ "$DATABASE_URL" down

migrate-status:
    goose -dir migrations __GOOSE__ "$DATABASE_URL" status

# create a migration: just migrate-new add_orders
migrate-new name:
    goose -dir migrations -s create {{name}} sql
`

// The Atlas recipes for ent projects. Atlas reads the ent schema, replays
// migrations/ on the scratch database behind --dev-url, and writes the
// difference as a new SQL file.
const tplJustAtlas = `
# write a migration from the ent schema: just migrate-new add_orders
migrate-new name:
    atlas migrate diff {{name}} --dir "file://migrations" --to "ent://ent/schema" --dev-url "__ATLAS_DEV__"

# apply pending migrations
migrate:
    atlas migrate apply --dir "file://migrations" --url "$ATLAS_URL"

# roll back the last migration
migrate-down:
    atlas migrate down --dir "file://migrations" --url "$ATLAS_URL" --dev-url "__ATLAS_DEV__"

migrate-status:
    atlas migrate status --dir "file://migrations" --url "$ATLAS_URL"
`

// atlasURLs holds, per database, the default ATLAS_URL and the scratch
// database Atlas uses to compute a migration. The docker:// ones start a
// throwaway container matching the image in docker-compose.yml.
var atlasURLs = map[string]struct{ url, dev string }{
	"postgres": {"postgres://postgres:postgres@localhost:5432/__APP__?sslmode=disable", "docker://postgres/17/dev?search_path=public"},
	"mysql":    {"mysql://root:root@localhost:3306/__APP__", "docker://mysql/8.4/dev"},
	"sqlite":   {"sqlite://__APP__.db?_fk=1", "sqlite://file?mode=memory&_fk=1"},
}

// migrations holds the goose driver name and a starter migration per database.
var migrations = map[string]struct{ driver, sql string }{
	"postgres": {"postgres", `
-- +goose Up
CREATE TABLE users (
    id         BIGSERIAL PRIMARY KEY,
    email      TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE users;
`},
	"mysql": {"mysql", `
-- +goose Up
CREATE TABLE users (
    id         BIGINT AUTO_INCREMENT PRIMARY KEY,
    email      VARCHAR(255) NOT NULL UNIQUE,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE users;
`},
	"sqlite": {"sqlite3", `
-- +goose Up
CREATE TABLE users (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    email      TEXT NOT NULL UNIQUE,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE users;
`},
}

// ---------- static templates ----------

const tplConfig = `
// Package config loads and validates settings from the environment (and .env
// in development). A missing required variable stops the app at startup.
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv   string §env:"APP_ENV" envDefault:"development"§
	Port     string §env:"PORT" envDefault:"8080"§
	LogLevel string §env:"LOG_LEVEL" envDefault:"info"§
__FIELDS__
	Features Features §envPrefix:"FEATURE_"§
}

// Features are env-based feature flags. Add a bool field per flag and set
// FEATURE_<NAME>=true in the environment; check it as cfg.Features.<Name>.
type Features struct {
	Example bool §env:"EXAMPLE" envDefault:"false"§
}

// Load reads .env if present (real environment variables win), then parses
// and validates the environment.
func Load() (Config, error) {
	_ = godotenv.Load()
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}
`

const tplLogger = `
// Package logger configures zerolog.
package logger

import (
	"io"
	"os"
	"time"

	"github.com/rs/zerolog"
)

// New returns a pretty console logger in development and JSON otherwise.
func New(level, appEnv string) zerolog.Logger {
	lvl, err := zerolog.ParseLevel(level)
	if err != nil || lvl == zerolog.NoLevel {
		lvl = zerolog.InfoLevel
	}
	var out io.Writer = os.Stdout
	if appEnv == "development" {
		out = zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.Kitchen}
	}
	return zerolog.New(out).Level(lvl).With().Timestamp().Logger()
}
`

const tplQueue = `
// Package queue wraps CloudAMQP's Go client (github.com/cloudamqp/amqp-client.go).
// The client reconnects on its own and re-declares queues and consumers, so
// handlers may see a message twice after a dropped connection: keep them idempotent.
package queue

import (
	"context"
	"fmt"
	"sync"

	amqp "github.com/cloudamqp/amqp-client.go"
)

type Client struct {
	c      *amqp.Client
	mu     sync.Mutex
	queues map[string]*amqp.Queue
}

// Connect opens the connection. Pass the instance URL from the CloudAMQP
// console (amqps://user:pass@host/vhost).
func Connect(ctx context.Context, url string) (*Client, error) {
	c, err := amqp.NewClient(ctx, url, nil)
	if err != nil {
		return nil, fmt.Errorf("connect rabbitmq: %w", err)
	}
	return &Client{c: c, queues: map[string]*amqp.Queue{}}, nil
}

// queue declares a durable queue once and reuses it afterwards.
func (c *Client) queue(ctx context.Context, name string) (*amqp.Queue, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if q, ok := c.queues[name]; ok {
		return q, nil
	}
	q, err := c.c.Queue(ctx, name, nil)
	if err != nil {
		return nil, fmt.Errorf("declare queue %s: %w", name, err)
	}
	c.queues[name] = q
	return q, nil
}

// Publish sends a persistent message and returns once the broker confirms it.
func (c *Client) Publish(ctx context.Context, queueName string, body []byte) error {
	q, err := c.queue(ctx, queueName)
	if err != nil {
		return err
	}
	return q.Publish(ctx, amqp.Message{Body: body})
}

// Subscribe passes each message to handle. A nil return acks the message; an
// error rejects and requeues it. Stop with the returned subscription's Cancel.
func (c *Client) Subscribe(ctx context.Context, queueName string, handle func(ctx context.Context, body []byte) error) (*amqp.Subscription, error) {
	q, err := c.queue(ctx, queueName)
	if err != nil {
		return nil, err
	}
	return q.Subscribe(ctx, func(ctx context.Context, d *amqp.Delivery) error {
		return handle(ctx, d.Body)
	}, nil)
}

func (c *Client) Close() { _ = c.c.Close() }
`

const tplMongo = `
// Package database opens the application's MongoDB connection
// (go.mongodb.org/mongo-driver/v2).
package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Open connects, pings and returns the database named in the URL path
// (mongodb://host:27017/<database>). Get a collection with db.Collection("users").
func Open(url string) (*mongo.Database, error) {
	name := databaseName(url)
	if name == "" {
		return nil, errors.New("open database: the URL has no database name (mongodb://host:27017/<database>)")
	}
	client, err := mongo.Connect(options.Client().ApplyURI(url).SetMaxPoolSize(10))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return client.Database(name), nil
}

// databaseName returns the path part of a MongoDB URL, without the query.
func databaseName(url string) string {
	_, rest, _ := strings.Cut(url, "://")
	_, path, _ := strings.Cut(rest, "/")
	name, _, _ := strings.Cut(path, "?")
	return name
}

func Close(db *mongo.Database) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = db.Client().Disconnect(ctx)
}
`

const tplCache = `
// Package cache connects to Redis (github.com/redis/go-redis/v9).
package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Connect parses the URL (redis://user:pass@host:6379/0, or rediss:// for
// TLS), pings the server and returns the client. The client is safe to share
// between goroutines:
//
//	err := rdb.Set(ctx, "key", "value", time.Hour).Err()
//	val, err := rdb.Get(ctx, "key").Result() // err is redis.Nil when the key is missing
func Connect(ctx context.Context, url string) (*redis.Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return rdb, nil
}
`

const tplSearch = `
// Package search connects to OpenSearch (github.com/opensearch-project/opensearch-go/v4).
package search

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/opensearch-project/opensearch-go/v4"
	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"
)

// Connect pings the cluster and returns the client. A user and password in
// the URL (https://user:pass@host:9200) are sent as basic auth. The client is
// safe to share between goroutines:
//
//	_, err := osc.Index(ctx, opensearchapi.IndexReq{Index: "users", DocumentID: "1", Body: strings.NewReader(doc)})
//	resp, err := osc.Search(ctx, &opensearchapi.SearchReq{Indices: []string{"users"}, Body: strings.NewReader(query)})
func Connect(ctx context.Context, rawURL string) (*opensearchapi.Client, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse opensearch url: %w", err)
	}
	cfg := opensearch.Config{}
	if u.User != nil {
		cfg.Username = u.User.Username()
		cfg.Password, _ = u.User.Password()
		u.User = nil
	}
	cfg.Addresses = []string{u.String()}

	client, err := opensearchapi.NewClient(opensearchapi.Config{Client: cfg})
	if err != nil {
		return nil, fmt.Errorf("connect opensearch: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := client.Ping(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("ping opensearch: %w", err)
	}
	defer resp.Body.Close()
	if resp.IsError() {
		return nil, fmt.Errorf("ping opensearch: %s", resp.Status())
	}
	return client, nil
}
`

const tplEntGenerate = `
package ent

//go:generate go run -mod=mod entgo.io/ent/cmd/ent generate ./schema
`

const tplEntSchema = `
// Package schema holds the ent entity definitions. Edit or add schemas here,
// then run "just generate".
package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// User is an example entity - replace it with your own.
type User struct {
	ent.Schema
}

func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("email").Unique(),
		field.String("name").Default(""),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}
`

const tplJustGenerate = `
# regenerate the ent client after editing ent/schema
generate:
    go generate ./ent
`

const tplGitignore = `
.env
tmp/
bin/
*.db
`

const tplDockerignore = `
.git
.env
tmp/
bin/
*.db
`

const tplAir = `
root = "."
tmp_dir = "tmp"

[build]
cmd = "go build -o ./tmp/main ./cmd/__APP__"
bin = "./tmp/main"
include_ext = ["go", "env"]
exclude_dir = ["tmp", "bin", "vendor"]
delay = 500
stop_on_error = true

[misc]
clean_on_exit = true
`

const tplJustfile = `
set dotenv-load

app := "__APP__"

# list recipes
default:
    @just --list

# one-time setup: install air, download modules
setup:
    go install github.com/air-verse/air@latest
    go mod download

# run with live reload
dev:
    air

# run once
run:
    go run ./cmd/{{app}}

# compile to bin/
build:
    go build -o bin/{{app}} ./cmd/{{app}}

test:
    go test ./...

lint:
    go vet ./...

fmt:
    gofmt -w .

tidy:
    go mod tidy

docker-build:
    docker build -t {{app}} .

docker-run: docker-build
    docker run --rm -p 8080:8080 --env-file .env {{app}}
`

const tplDockerfile = `
FROM golang:__GOVERSION__-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/__APP__

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
ENV APP_ENV=production
EXPOSE 8080
ENTRYPOINT ["/app"]
`

// requestLog is shared by the frameworks that use plain net/http middleware.
const requestLog = `
func requestLogger(log zerolog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Info().Str("method", r.Method).Str("path", r.URL.Path).Dur("took", time.Since(start)).Msg("request")
	})
}
`

var servers = map[string]string{
	"nethttp": `
// Package server wires the HTTP routes.
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/rs/zerolog"
)

type Server struct{ http *http.Server }

func New(log zerolog.Logger) *Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"status\":\"ok\"}"))
	})
	return &Server{http: &http.Server{Handler: requestLogger(log, mux), ReadHeaderTimeout: 10 * time.Second}}
}

func (s *Server) Start(addr string) error {
	s.http.Addr = addr
	return s.http.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error { return s.http.Shutdown(ctx) }
` + requestLog,

	"chi": `
// Package server wires the HTTP routes.
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"
)

type Server struct{ http *http.Server }

func New(log zerolog.Logger) *Server {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"status\":\"ok\"}"))
	})
	return &Server{http: &http.Server{Handler: requestLogger(log, r), ReadHeaderTimeout: 10 * time.Second}}
}

func (s *Server) Start(addr string) error {
	s.http.Addr = addr
	return s.http.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error { return s.http.Shutdown(ctx) }
` + requestLog,

	"gin": `
// Package server wires the HTTP routes.
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

type Server struct{ http *http.Server }

func New(log zerolog.Logger) *Server {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Info().Str("method", c.Request.Method).Str("path", c.Request.URL.Path).
			Int("status", c.Writer.Status()).Dur("took", time.Since(start)).Msg("request")
	})
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	return &Server{http: &http.Server{Handler: r, ReadHeaderTimeout: 10 * time.Second}}
}

func (s *Server) Start(addr string) error {
	s.http.Addr = addr
	return s.http.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error { return s.http.Shutdown(ctx) }
`,

	"echo": `
// Package server wires the HTTP routes.
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/rs/zerolog"
)

type Server struct{ echo *echo.Echo }

func New(log zerolog.Logger) *Server {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Use(middleware.Recover(), func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			err := next(c)
			log.Info().Str("method", c.Request().Method).Str("path", c.Request().URL.Path).
				Int("status", c.Response().Status).Dur("took", time.Since(start)).Msg("request")
			return err
		}
	})
	e.GET("/healthz", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	return &Server{echo: e}
}

func (s *Server) Start(addr string) error { return s.echo.Start(addr) }

func (s *Server) Shutdown(ctx context.Context) error { return s.echo.Shutdown(ctx) }
`,

	"echo5": `
// Package server wires the HTTP routes.
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/rs/zerolog"
)

type Server struct{ http *http.Server }

func New(log zerolog.Logger) *Server {
	e := echo.New()
	e.Use(middleware.Recover(), func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			start := time.Now()
			err := next(c)
			status := 0
			if resp, uerr := echo.UnwrapResponse(c.Response()); uerr == nil {
				status = resp.Status
			}
			log.Info().Str("method", c.Request().Method).Str("path", c.Request().URL.Path).
				Int("status", status).Dur("took", time.Since(start)).Msg("request")
			return err
		}
	})
	e.GET("/healthz", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	return &Server{http: &http.Server{Handler: e, ReadHeaderTimeout: 10 * time.Second}}
}

func (s *Server) Start(addr string) error {
	s.http.Addr = addr
	return s.http.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error { return s.http.Shutdown(ctx) }
`,

	"fiber": `
// Package server wires the HTTP routes.
package server

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/rs/zerolog"
)

type Server struct{ app *fiber.App }

func New(log zerolog.Logger) *Server {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Use(recover.New(), func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		log.Info().Str("method", c.Method()).Str("path", c.Path()).
			Int("status", c.Response().StatusCode()).Dur("took", time.Since(start)).Msg("request")
		return err
	})
	app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})
	return &Server{app: app}
}

func (s *Server) Start(addr string) error { return s.app.Listen(addr) }

func (s *Server) Shutdown(ctx context.Context) error { return s.app.ShutdownWithContext(ctx) }
`,
}
