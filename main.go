package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"antigravity-stats/internal/server"
	"antigravity-stats/internal/stats"
)

//go:embed web/*
var embeddedWeb embed.FS

func main() {
	if len(os.Args) > 1 && os.Args[1] == "projects" {
		os.Exit(runProjectsCLI(os.Args[2:], os.Stdout, os.Stderr))
	}
	defaults := stats.DefaultConfig()
	addr := flag.String("addr", "127.0.0.1:8787", "endereço HTTP do servidor local")
	antigravityDir := flag.String("antigravity-dir", defaults.AntigravityDir, "diretório de dados do Antigravity")
	cliDir := flag.String("cli-dir", defaults.CLIDir, "diretório de dados do Antigravity CLI")
	sdkDir := flag.String("sdk-dir", defaults.SDKDir, "diretório de dados do Antigravity SDK (app_data_dir; múltiplos separados por ':' no Linux/macOS)")
	pricingPath := flag.String("pricing", "", "arquivo JSON opcional com preços por 1M tokens")
	projectsPath := flag.String("projects", "", "arquivo JSON opcional que agrupa pastas em projetos: {\"nome\": [\"/caminho/a\", \"/caminho/antigo\"]}")
	summaryOnly := flag.Bool("summary", false, "imprime o resumo agregado em JSON e encerra")
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintf(out, "Uso: %s [opções]\n", os.Args[0])
		fmt.Fprintf(out, "     %s <subcomando> [opções]\n\n", os.Args[0])
		fmt.Fprintln(out, "Subcomandos:")
		fmt.Fprintln(out, "  projects    Gerencia o agrupamento de pastas/regex em projetos (list, add, remove, test)")
		fmt.Fprintf(out, "              Execute '%s projects -h' para detalhes.\n\n", os.Args[0])
		fmt.Fprintln(out, "Opções:")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *projectsPath == "" {
		// Fall back to the per-user projects file when present.
		if dir, err := os.UserConfigDir(); err == nil {
			p := filepath.Join(dir, "antigravity-stats", "projects.json")
			if _, err := os.Stat(p); err == nil {
				*projectsPath = p
			}
		}
	}

	cfg := stats.Config{
		AntigravityDir: *antigravityDir,
		CLIDir:         *cliDir,
		SDKDir:         *sdkDir,
		PricingPath:    *pricingPath,
		ProjectsPath:   *projectsPath,
	}

	if *summaryOnly {
		ds, err := stats.Load(cfg)
		if err != nil {
			log.Fatalf("erro ao carregar sessões: %v", err)
		}
		resp := stats.BuildResponse(ds, stats.Filter{TelemetryMode: stats.TelemetryTokens})
		out, err := json.MarshalIndent(map[string]any{
			"summary":  resp.Summary,
			"facets":   resp.Facets,
			"warnings": resp.Warnings,
		}, "", "  ")
		if err != nil {
			log.Fatalf("erro ao serializar resumo: %v", err)
		}
		fmt.Println(string(out))
		return
	}

	webFS, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		log.Fatalf("erro ao preparar assets web: %v", err)
	}

	srv, err := server.New(cfg, webFS)
	if err != nil {
		log.Fatalf("erro ao carregar sessões: %v", err)
	}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		fmt.Printf("Antigravity Stats disponível em http://%s\n", *addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("erro no servidor HTTP: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}
