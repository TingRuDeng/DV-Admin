package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/config"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/importdjango"
)

func runImportDjango(args []string) int {
	flags := flag.NewFlagSet("import-django", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	srcDir := flags.String("src", "", "Django NDJSON bundle 目录")
	dryRun := flags.Bool("dry-run", false, "只执行预检，不写数据库")
	if err := flags.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "import-django 参数错误: %v\n", err)
		printUsage()
		return 2
	}
	if flags.NArg() != 0 || strings.TrimSpace(*srcDir) == "" {
		printUsage()
		return 2
	}
	cfg, err := config.LoadMigrate()
	if err != nil {
		fmt.Fprintf(os.Stderr, "配置校验失败: %v\n", err)
		return 1
	}
	report, err := importdjango.Run(
		context.Background(),
		cfg.DatabaseURL,
		strings.TrimSpace(*srcDir),
		*dryRun,
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "import-django 失败: %v\n", err)
		return 1
	}
	fmt.Print(report.String())
	return 0
}
