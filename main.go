package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/atotto/clipboard"
	"github.com/trckpxl/lens-standalone-go/client"
)

func main() {
	var copyToClipboard bool
	var saveToText bool
	var filteredArgs []string

	for _, arg := range os.Args[1:] {
		switch arg {
		case "--clip":
			copyToClipboard = true
		case "--text":
			saveToText = true
		default:
			if strings.HasPrefix(arg, "-") {
				// Ignore or handle other flags if any
				continue
			}
			filteredArgs = append(filteredArgs, arg)
		}
	}

	if len(filteredArgs) == 0 {
		fmt.Fprintf(os.Stderr, "Usage: %s <path_to_image> [--clip] [--text]\n", os.Args[0])
		os.Exit(1)
	}

	imagePath := filteredArgs[0]
	silent := copyToClipboard || saveToText

	if !silent {
		fmt.Printf("Processing image: %s\n", imagePath)
	}

	lensClient := client.NewLensClient("")
	result, err := lensClient.ProcessImagePath(imagePath, "en")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if !silent {
		fmt.Println("--- Full Text ---")
		fmt.Println(result.FullText)

		fmt.Println("\n--- Detailed Structure ---")
		fmt.Printf("Found %d paragraphs.\n", len(result.Paragraphs))
		for i, para := range result.Paragraphs {
			fmt.Printf("Paragraph %d: %d lines\n", i+1, len(para.Lines))
			if len(para.Lines) > 0 && para.Lines[0].Geometry != nil {
				geom := para.Lines[0].Geometry
				fmt.Printf("  -> First line pos: x=%.2f, y=%.2f, w=%.2f\n", geom.CenterX, geom.CenterY, geom.Width)
			}
		}

		if result.Translation != nil {
			fmt.Println("\n--- Translation ---")
			fmt.Println(*result.Translation)
		}
		fmt.Println("------------------")
	}

	if copyToClipboard {
		err := clipboard.WriteAll(result.FullText)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error copying to clipboard: %v\n", err)
		} else if !silent {
			fmt.Println("Result successfully copied to clipboard!")
		}
	}

	if saveToText {
		// Change extension to .txt
		ext := filepath.Ext(imagePath)
		outputPath := strings.TrimSuffix(imagePath, ext) + ".txt"

		err := os.WriteFile(outputPath, []byte(result.FullText), 0644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error writing to file: %v\n", err)
		} else if !silent {
			fmt.Printf("Result successfully saved to %q\n", outputPath)
		}
	}
}
