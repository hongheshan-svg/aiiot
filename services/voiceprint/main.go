// Command voiceprint is the speaker embedding service: it turns a recording
// into a vector and does nothing else. It keeps nothing and writes nothing.
// See docs/voiceprint.md.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// modelName is the model the service is made for; the hash of the file in use
// is added, so that voiceprints of different files are never compared.
const modelName = "campplus-zh-en-16k"

// minToken is the least length of the token: it is the only protection.
const minToken = 16

func main() {
	health := flag.Bool("health", false, "check that the service of this machine answers, and exit")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	listen := env("VOICEPRINT_LISTEN", "127.0.0.1:8100")
	var err error
	if *health {
		err = checkHealth(listen)
	} else {
		err = run(listen, log)
	}
	if err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func checkHealth(listen string) error {
	_, port, ok := strings.Cut(listen, ":")
	if !ok {
		return errors.New("VOICEPRINT_LISTEN is not host:port")
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("health: status %d", res.StatusCode)
	}
	return nil
}

func token() (string, error) {
	t := os.Getenv("VOICEPRINT_TOKEN")
	if file := os.Getenv("VOICEPRINT_TOKEN_FILE"); t == "" && file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return "", fmt.Errorf("read the token file: %w", err)
		}
		t = strings.TrimSpace(string(b))
	}
	if len(t) < minToken {
		return "", fmt.Errorf("VOICEPRINT_TOKEN or VOICEPRINT_TOKEN_FILE must give a token of at least %d characters", minToken)
	}
	return t, nil
}

func concurrency() (int, error) {
	v := os.Getenv("VOICEPRINT_CONCURRENCY")
	if v == "" {
		return max(1, runtime.GOMAXPROCS(0)/2), nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 1024 {
		return 0, errors.New("VOICEPRINT_CONCURRENCY must be a number from 1 to 1024")
	}
	return n, nil
}

// identify names the model file.
func identify(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open the model (see download-model.sh): %w", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("read the model: %w", err)
	}
	return modelName + "@" + hex.EncodeToString(h.Sum(nil))[:12], nil
}

func run(listen string, log *slog.Logger) error {
	secret, err := token()
	if err != nil {
		return err
	}
	n, err := concurrency()
	if err != nil {
		return err
	}
	path := env("VOICEPRINT_MODEL", "models/model.onnx")
	model, err := identify(path)
	if err != nil {
		return err
	}
	e, err := openEngine(path)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              listen,
		Handler:           newServer(e, model, secret, n, log).handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Info("listening", "address", listen, "model", model, "concurrency", n)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
