// gopot : honeypot léger à faible interaction (FTP, Telnet, HTTP).
package main

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	host := flag.String("host", "127.0.0.1", "adresse d'écoute")
	ftp := flag.String("ftp", "2121", "port FTP (vide = désactivé)")
	telnet := flag.String("telnet", "2323", "port Telnet (vide = désactivé)")
	web := flag.String("http", "8080", "port HTTP (vide = désactivé)")
	logPath := flag.String("log", "events.jsonl", "fichier journal")
	maxMB := flag.Int64("max-log", 50, "taille maximale du journal en Mo")
	flag.Parse()

	if *maxMB < 1 {
		slog.Error("-max-log doit être au moins égal à 1")
		os.Exit(1)
	}
	f, err := openLog(*logPath, *maxMB<<20)
	if err != nil {
		slog.Error("journal inaccessible", "err", err)
		os.Exit(1)
	}
	defer f.Close()
	log := slog.New(slog.NewJSONHandler(io.MultiWriter(os.Stdout, f), nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	services := []Service{
		{"ftp", *ftp, serveFTP},
		{"telnet", *telnet, serveTelnet},
		{"http", *web, serveHTTP},
	}
	if err := NewServer(*host, log).Run(ctx, services); err != nil {
		log.Error("arrêt sur erreur", "err", err)
		os.Exit(1)
	}
}
