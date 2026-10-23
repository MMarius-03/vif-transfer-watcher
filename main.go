package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kardianos/service"

	"vif_watcher/config"
	"vif_watcher/logger"
	"vif_watcher/watcher"
)

type program struct {
	cfg    config.Config
	log    *logger.Logger
	cancel context.CancelFunc
	done   chan struct{}
}

const version = "1.6.6"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "run":
			exit(runForeground(os.Args[2:]))
		case "once":
			exit(runOnce(os.Args[2:]))
		case "process":
			exit(runProcess(os.Args[2:]))
		case "process-prices":
			exit(runProcessPrices(os.Args[2:]))
		case "install", "start", "stop", "restart", "uninstall":
			exit(runServiceControl(os.Args[1], os.Args[2:]))
		case "help", "-h", "--help":
			usage()
			return
		case "version", "--version":
			fmt.Println(version)
			return
		}
	}

	cfg, _, err := config.Load("")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	log := logger.New(cfg.LogFolder)
	prg := &program{cfg: cfg, log: log}
	svc, err := newService(prg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := svc.Run(); err != nil {
		log.Errorf("Service run error: %v", err)
		os.Exit(1)
	}
}

func runForeground(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	configPath := fs.String("config", "", "cale config.json")
	_ = fs.Parse(args)

	cfg, _, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	log := logger.New(cfg.LogFolder)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return watcher.New(cfg, log).Run(ctx)
}

func runOnce(args []string) error {
	fs := flag.NewFlagSet("once", flag.ExitOnError)
	configPath := fs.String("config", "", "cale config.json")
	noMove := fs.Bool("no-move", false, "nu muta fisierele procesate")
	ignoreStability := fs.Bool("ignore-stability", false, "proceseaza fara asteptarea de stabilitate")
	_ = fs.Parse(args)

	cfg, _, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	log := logger.New(cfg.LogFolder)
	outs, err := watcher.New(cfg, log).ProcessAvailable(watcher.ProcessOptions{
		MoveFiles:       !*noMove,
		IgnoreStability: *ignoreStability,
	})
	for _, out := range outs {
		fmt.Println(out)
	}
	return err
}

func runProcess(args []string) error {
	fs := flag.NewFlagSet("process", flag.ExitOnError)
	configPath := fs.String("config", "", "cale config.json")
	transferArg := fs.String("transfer", "", "fisier transfer PDF; pentru mai multe, separa cu ;")
	trasaArg := fs.String("trasabilitate", "", "fisier trasabilitate PDF; pentru mai multe, separa cu ;")
	priceArg := fs.String("pret", "", "fisier pret PDF; pentru mai multe, separa cu ;")
	output := fs.String("output", "", "folder output optional")
	_ = fs.Parse(args)

	if *transferArg == "" || *trasaArg == "" || *priceArg == "" {
		return fmt.Errorf("process cere --transfer, --trasabilitate si --pret")
	}
	cfg, _, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if *output != "" {
		cfg.OutputFolder = absOrClean(*output)
	}
	log := logger.New(cfg.LogFolder)
	trasaPaths := splitPaths(*trasaArg)
	if len(trasaPaths) != 1 {
		return fmt.Errorf("process cere exact un fisier --trasabilitate")
	}
	outs, err := watcher.New(cfg, log).ProcessTransferPriceFiles(splitPaths(*transferArg), trasaPaths[0], splitPaths(*priceArg))
	for _, out := range outs {
		fmt.Println(out)
	}
	return err
}

func runProcessPrices(args []string) error {
	fs := flag.NewFlagSet("process-prices", flag.ExitOnError)
	configPath := fs.String("config", "", "cale config.json")
	transferArg := fs.String("transfer", "", "optional: fisiere transfer PDF; pentru mai multe, separa cu ;")
	trasaArg := fs.String("trasabilitate", "", "fisier trasabilitate PDF")
	priceArg := fs.String("pret", "", "fisier pret PDF; pentru mai multe, separa cu ;")
	output := fs.String("output", "", "folder output optional")
	_ = fs.Parse(args)

	if *trasaArg == "" || *priceArg == "" {
		return fmt.Errorf("process-prices cere --trasabilitate si --pret")
	}
	cfg, _, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if *output != "" {
		cfg.OutputFolder = absOrClean(*output)
	}
	log := logger.New(cfg.LogFolder)
	outs, err := watcher.New(cfg, log).ProcessPriceCatalogFilesWithTransfers(absOrClean(*trasaArg), splitPaths(*priceArg), splitPaths(*transferArg))
	for _, out := range outs {
		fmt.Println(out)
	}
	return err
}

func runServiceControl(command string, args []string) error {
	fs := flag.NewFlagSet(command, flag.ExitOnError)
	configPath := fs.String("config", "", "cale config.json")
	_ = fs.Parse(args)

	cfg, _, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	prg := &program{cfg: cfg, log: logger.New(cfg.LogFolder)}
	svc, err := newService(prg)
	if err != nil {
		return err
	}
	return service.Control(svc, command)
}

func newService(prg *program) (service.Service, error) {
	svcConfig := &service.Config{
		Name:        "VIFTransferWatcher",
		DisplayName: "VIF Transfer Report Watcher",
		Description: "Monitorizeaza trei foldere VIF si genereaza rapoarte Transfer si Trasabilitate cu Preturi.",
	}
	return service.New(prg, svcConfig)
}

func (p *program) Start(s service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.done = make(chan struct{})
	go func() {
		defer close(p.done)
		if err := watcher.New(p.cfg, p.log).Run(ctx); err != nil {
			p.log.Errorf("Watcher error: %v", err)
		}
	}()
	return nil
}

func (p *program) Stop(s service.Service) error {
	if p.cancel != nil {
		p.cancel()
	}
	if p.done != nil {
		select {
		case <-p.done:
		case <-time.After(25 * time.Second):
			p.log.Warnf("Oprirea a depasit 25s; Windows va finaliza procesul. Iesirile sunt publicate atomic.")
		}
	}
	return nil
}

func splitPaths(raw string) []string {
	parts := strings.Split(raw, ";")
	paths := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			paths = append(paths, absOrClean(part))
		}
	}
	return paths
}

func absOrClean(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

func usage() {
	fmt.Println(`Utilizare:
  vif_watcher.exe run
  vif_watcher.exe once [-no-move] [-ignore-stability]
  vif_watcher.exe process --transfer "transfer.pdf" --trasabilitate "trasa.pdf" --pret "pret.pdf" [--output "rapoarte finale"]
  vif_watcher.exe process-prices --trasabilitate "trasa.pdf" --pret "pret.pdf" [--transfer "transfer.pdf;transfer2.pdf"] [--output "rapoarte finale"]
  vif_watcher.exe version
  vif_watcher.exe install|start|stop|restart|uninstall`)
}

func exit(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}
