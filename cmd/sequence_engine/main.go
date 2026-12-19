package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/rclancey/automation"
)

type argsType struct {
	broker    string
	configDir string
}

func parseArgs() argsType {
	var args argsType
	flag.StringVar(&args.broker, "broker", "localhost", "MQTT broker hostname")
	flag.StringVar(&args.configDir, "config", "./config", "path to config files")
	flag.Parse()
	return args
}

func loadConfig(fn string) (*automation.Automation, error) {
	f, err := os.Open(fn)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	var obj automation.Automation
	err = dec.Decode(&obj)
	if err != nil {
		return nil, err
	}
	return &obj, nil
}

func main() {
	args := parseArgs()
	auto, err := automation.NewAutomation(
		automation.WithMqttHost(args.broker),
		automation.WithIoDirectory(filepath.Join(args.configDir, "io")),
		automation.WithSequenceDirectory(filepath.Join(args.configDir, "sequences")),
	)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	auto.Start(ctx)
	<-ctx.Done()
}
