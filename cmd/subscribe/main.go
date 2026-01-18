package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Achill113/transcoder/internal/copier"
	"github.com/Achill113/transcoder/internal/core"
	"github.com/joho/godotenv"
	amqp "github.com/rabbitmq/amqp091-go"
)

type VideoTranscodeJob struct {
	MediaType string    `json:"media_type"`
	Title     string    `json:"title"`
	Path      string    `json:"path"`
	Source    string    `json:"source"`
	Timestamp time.Time `json:"timestamp"`
}

func logf(format string, args ...any) {
	ts := time.Now().Format("15:04:05")
	fmt.Printf("[%s] %s\n", ts, fmt.Sprintf(format, args...))
}

func processJob(job VideoTranscodeJob, server, stageDir string, cp copier.Copier) error {
	ctx := context.Background()
	runner := exec.Command

	logf("Processing job: %s", job.Title)
	logf("Remote path: %s", job.Path)

	// Copy file from remote server to local staging
	logf("Copying from remote server...")
	localInput, err := cp.CopyFrom(server, job.Path, stageDir, nil)
	if err != nil {
		return fmt.Errorf("failed to copy from remote: %w", err)
	}
	logf("Copied locally: %s", filepath.Base(localInput))

	// Transcode the file
	localOutput := strings.TrimSuffix(localInput, filepath.Ext(localInput)) + "_h265.mkv"
	logf("Transcoding to: %s", filepath.Base(localOutput))

	if err := core.Transcode(ctx, localInput, localOutput, runner, nil); err != nil {
		// Clean up local input file on transcode failure
		os.Remove(localInput)
		return fmt.Errorf("failed to transcode: %w", err)
	}
	logf("Transcode complete")

	// Upload transcoded file back to remote server
	remoteDir := filepath.Dir(job.Path)
	logf("Uploading to remote server...")
	if err := cp.CopyTo(server, localOutput, remoteDir, nil); err != nil {
		// Clean up both local files on upload failure
		os.Remove(localInput)
		os.Remove(localOutput)
		return fmt.Errorf("failed to copy to remote: %w", err)
	}
	logf("Upload complete")

	// Remove original file from remote server
	logf("Removing original file from remote server...")
	if err := runner("ssh", server, "rm", "-f", "--", job.Path).Run(); err != nil {
		logf("Warning: failed to remove original file from remote: %v", err)
		// Don't fail the job if we can't remove the original
	} else {
		logf("Removed original file from remote server")
	}

	// Clean up local files
	if err := os.Remove(localInput); err != nil {
		logf("Warning: failed to remove local input file: %v", err)
	}
	if err := os.Remove(localOutput); err != nil {
		logf("Warning: failed to remove local output file: %v", err)
	}

	logf("Job complete: %s", job.Title)
	return nil
}

func main() {
	// Load .env file if it exists (ignore error if file doesn't exist)
	_ = godotenv.Load()

	// Get configuration from environment
	queueUrl := os.Getenv("QUEUE_URL")
	if queueUrl == "" {
		logf("ERROR: QUEUE_URL environment variable is required")
		os.Exit(1)
	}

	queueName := os.Getenv("QUEUE_NAME")
	if queueName == "" {
		queueName = "transcode_jobs"
	}

	server := os.Getenv("SERVER")
	if server == "" {
		logf("ERROR: SERVER environment variable is required (e.g., user@host)")
		os.Exit(1)
	}

	stageDir := os.Getenv("STAGE")
	if stageDir == "" {
		stageDir = os.TempDir()
	}

	// Ensure staging directory exists
	if err := os.MkdirAll(stageDir, 0755); err != nil {
		logf("ERROR: failed to create staging directory: %v", err)
		os.Exit(1)
	}

	// Select appropriate copier (rsync or scp)
	runner := exec.Command
	cp, err := copier.SelectCopier(runner)
	if err != nil {
		logf("ERROR: %v", err)
		os.Exit(1)
	}

	// Connect to RabbitMQ
	logf("Connecting to RabbitMQ at %s", queueUrl)
	conn, err := amqp.Dial(queueUrl)
	if err != nil {
		logf("ERROR: failed to connect to RabbitMQ: %v", err)
		os.Exit(1)
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		logf("ERROR: failed to open channel: %v", err)
		os.Exit(1)
	}
	defer ch.Close()

	// Ensure queue exists
	_, err = ch.QueueDeclare(
		queueName,
		true,  // durable
		false, // delete when unused
		false, // exclusive
		false, // no-wait
		nil,   // arguments
	)
	if err != nil {
		logf("ERROR: failed to declare queue: %v", err)
		os.Exit(1)
	}

	// Set QoS to process one message at a time
	err = ch.Qos(
		1,     // prefetch count - only fetch 1 message at a time
		0,     // prefetch size
		false, // global
	)
	if err != nil {
		logf("ERROR: failed to set QoS: %v", err)
		os.Exit(1)
	}

	msgs, err := ch.Consume(
		queueName,
		"",    // consumer tag
		false, // auto-ack - we'll manually ack after processing
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,   // args
	)
	if err != nil {
		logf("ERROR: failed to start consuming: %v", err)
		os.Exit(1)
	}

	logf("Connected to queue '%s', waiting for messages...", queueName)
	logf("Server: %s", server)
	logf("Staging directory: %s", stageDir)

	preset := os.Getenv("PRESET")
	if preset == "" {
		preset = "H.265 VCN 1080p"
	}
	logf("Preset: %s", preset)  // Note: actual preset is determined by core.getPreset()

	forever := make(chan bool)

	go func() {
		for d := range msgs {
			var job VideoTranscodeJob
			if err := json.Unmarshal(d.Body, &job); err != nil {
				logf("ERROR: failed to parse job: %v", err)
				d.Nack(false, false) // Don't requeue invalid messages
				continue
			}

			logf("Received job: %s (%s)", job.Title, job.Path)

			if err := processJob(job, server, stageDir, cp); err != nil {
				logf("ERROR: job failed: %v", err)
				// Nack and requeue the message for retry
				d.Nack(false, true)
			} else {
				// Acknowledge successful processing
				d.Ack(false)
			}
		}
	}()

	<-forever
}
