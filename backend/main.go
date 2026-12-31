package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"lumieres/backend/config"
	"lumieres/backend/internal/announce"
	"lumieres/backend/internal/api"
	"lumieres/backend/internal/artnet"
	"lumieres/backend/internal/catalog"
	"lumieres/backend/internal/engine"
	"lumieres/backend/internal/spotify"
	"lumieres/backend/internal/store"
)

func main() {
	_ = godotenv.Load()
	dataDir := envOr("DATA_DIR", "data")
	port := envOr("PORT", "8080")

	st := store.Open(os.Getenv("MONGO_URI"), envOr("MONGO_DB", "lumieres"), filepath.Join(dataDir, "show.json"), config.Show)
	soundsDir := filepath.Join(dataDir, "sounds")
	if n, err := config.InstallSounds(soundsDir, st.Sounds()); err != nil {
		log.Printf("sons du projet: %v", err)
	} else if n > 0 {
		log.Printf("sons du projet installés : %d", n)
	}
	en := engine.New()
	an, err := artnet.New()
	if err != nil {
		log.Fatalf("art-net: %v", err)
	}
	cat := catalog.New(dataDir, os.Getenv("UPCITEMDB_KEY"))
	sp := spotify.New(filepath.Join(dataDir, "spotify.json"), "http://127.0.0.1:"+port+api.SpotifyCallback)
	srv := api.New(st, en, an, cat, os.Getenv("DMX_GATEWAY_URL"), soundsDir, filepath.Join(dataDir, "tracks"), sp)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go st.Run(ctx)
	go an.Run(ctx)
	go srv.RunStatus(ctx)
	go en.Run(ctx, srv.Frame)

	httpSrv := &http.Server{Addr: ":" + port, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdown)
	}()

	if n, err := strconv.Atoi(port); err == nil {
		go announce.Run(ctx, n)
	}
	log.Printf("Lumières prêt : http://%s", net.JoinHostPort(cmp.Or(announce.LocalIP(), "localhost"), port))
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("http: %v", err)
	}

	srv.Close()

	// Leave the room dark rather than frozen on the last look.
	var dark [512]byte
	for range 3 {
		an.Send(&dark)
		time.Sleep(30 * time.Millisecond)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
