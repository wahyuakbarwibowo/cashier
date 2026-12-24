// Command kasir-api adalah backend AminMart Kasir.
//
//	kasir-api                      menjalankan server
//	kasir-api superadmin <email>   membuat super admin; password dibaca dari stdin
package main

import (
	"bufio"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := openDB(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()

	app := &App{db: db, mail: smtpFromEnv(), publicURL: strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"), digi: digiflazzFromEnv()}

	if len(os.Args) == 3 && os.Args[1] == "superadmin" {
		password, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if err := app.createSuperAdmin(ctx, os.Args[2], strings.TrimRight(password, "\r\n")); err != nil {
			log.Fatal(err)
		}
		log.Print("super admin dibuat")
		return
	}

	if app.digi != nil {
		log.Printf("PPOB aktif (mode uji: %t)", app.digi.testing)
		go app.ppobLoop(ctx)
	}

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           app.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("mendengarkan di %s", addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
