// Command bench measures one backend per process so only the baseline
// pays for the embedded module's package initialization.
package main

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"strconv"
	"time"
)

func readFile(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return data
}

func main() {
	if len(os.Args) != 6 {
		log.Fatal("usage: merge video audio output iterations format")
	}
	video, audio := readFile(os.Args[1]), readFile(os.Args[2])
	iterations, err := strconv.Atoi(os.Args[4])
	if err != nil || iterations < 1 {
		log.Fatal("expected positive iterations")
	}

	var output bytes.Buffer
	output.Grow(len(video) + len(audio) + 65536)
	times := make([]int64, iterations)
	for i := range times {
		output.Reset()
		start := time.Now()
		err := merge(bytes.NewReader(video), bytes.NewReader(audio), &output, os.Args[5])
		times[i] = time.Since(start).Nanoseconds()
		if err != nil {
			log.Fatal(err)
		}
	}
	if err := os.WriteFile(os.Args[3], output.Bytes(), 0600); err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(times); err != nil {
		log.Fatal(err)
	}
}
