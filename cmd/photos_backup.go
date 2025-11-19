package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"aws-photos-backup/internal/photosbackup"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func main() {
	useMock := flag.Bool("mock-s3", false, "Use mock S3 client (no real uploads)")
	dryRun := flag.Bool("dry-run", false, "Alias for --mock-s3; performs a dry run without real uploads")
	cfgPath := flag.String("config", "config.yaml", "Path to config file")
	region := flag.String("region", "", "Override AWS region from config")
	logLevel := flag.String("log-level", "info", "Log level: debug|info|warn|error")
	flag.Parse()

	// set log level (basic)
	if *logLevel == "debug" {
		log.SetFlags(log.LstdFlags | log.Lshortfile)
	}

	// create cancellable context that listens for SIGINT/SIGTERM
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		log.Println("Received signal, cancelling...")
		cancel()
	}()

	// dry-run aliases mock
	if *dryRun {
		*useMock = true
	}

	// create s3 client (mock or real)
	var s3Client photosbackup.S3API
	var err error
	if *useMock {
		s3Client, err = photosbackup.NewS3Client(true, nil)
		if err != nil {
			log.Fatalf("failed to create mock s3 client: %v", err)
		}
		log.Println("[INFO] Using mock S3 client. No real uploads will occur.")
	} else {
		// load config to get region if not provided
		cfg, err := photosbackup.LoadConfig(*cfgPath)
		if err != nil {
			log.Fatalf("Failed to load config: %v", err)
		}
		useRegion := cfg.Region
		if *region != "" {
			useRegion = *region
		}
		awsCfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(useRegion))
		if err != nil {
			log.Fatalf("failed to load AWS config: %v", err)
		}
		awsClient := s3.NewFromConfig(awsCfg)
		s3Client, err = photosbackup.NewS3Client(false, awsClient)
		if err != nil {
			log.Fatalf("failed to create s3 client: %v", err)
		}
	}

	// run the backup
	if err := photosbackup.RunBackup(ctx, *cfgPath, s3Client); err != nil {
		log.Fatalf("Backup failed: %v", err)
	}

	// friendly exit
	fmt.Println("Backup finished")
}
