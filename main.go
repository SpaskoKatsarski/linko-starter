package main

import (
	"bufio"
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"boot.dev/linko/internal/store"
)

type closeFunc func() error

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	httpPort := flag.Int("port", 8899, "port to listen on")
	dataDir := flag.String("data", "./data", "directory to store data")
	flag.Parse()

	status := run(ctx, cancel, *httpPort, *dataDir)
	cancel()
	os.Exit(status)
}

func run(ctx context.Context, cancel context.CancelFunc, httpPort int, dataDir string) int {
	// var logger = log.New(os.Stderr, "MESSAGE: ", log.LstdFlags)
	accessFile, err := os.Create("linko.access.log")
	if err != nil {
		log.Printf("failed to create access log: %v", err)
		return 1
	}
	defer accessFile.Close()

	fileName := os.Getenv("LINKO_LOG_FILE")
	logger, closeFunc, err := initializeLogger(fileName)

	defer func() {
		err := closeFunc()
		if err != nil {
			log.Printf("Error executing closing function: %v", err)
		}
	}()

	if err != nil {
		log.Printf("Error creating logger: %v", err)
		panic(err)
	}

	st, err := store.New(dataDir, logger)
	if err != nil {
		log.Printf("failed to create store: %v", err)
		return 1
	}
	s := newServer(*st, httpPort, cancel, logger)
	var serverErr error
	go func() {
		log.Printf("Linko is running on http://localhost:%d", httpPort)
		serverErr = s.start()
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.shutdown(shutdownCtx); err != nil {
		log.Printf("failed to shutdown server: %v", err)
		return 1
	}
	if serverErr != nil {
		log.Printf("server error: %v", serverErr)
		return 1
	}
	log.Printf("Linko is shutting down")
	return 0
}

func initializeLogger(fileName string) (*log.Logger, closeFunc, error) {
	if fileName != "" {
		file, err := os.OpenFile(fileName, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			return nil, nil, err
		}

		bufFile := bufio.NewWriterSize(file, 8192)
		logger := log.New(bufFile, "", log.LstdFlags)
		return logger, func() error {
			err := bufFile.Flush()
			if err != nil {
				return err
			}

			err = file.Close()
			if err != nil {
				return err
			}

			return nil
		}, nil
	}

	logger := log.New(os.Stderr, "", log.LstdFlags)
	return logger, nil, nil
}
